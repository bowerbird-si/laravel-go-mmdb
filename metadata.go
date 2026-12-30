package mmdb

import (
	"bytes"
	"maps"
	"math"
	"slices"
)

const (
	metadataMaxSearchBytes = 128 * 1024 // 131,072 bytes (128 KiB)
	dataSectionSeparator   = 16
)

var metadataMarker = []byte("\xab\xcd\xefMaxMind.com")

// Metadata holds the parsed metadata section of a MaxMind DB file
// (PHP: MaxMind\Db\Reader\Metadata).
// Use named fields in literals so new fields remain compatible.
type Metadata struct {
	// BinaryFormatMajorVersion is the MMDB binary format major version (2).
	BinaryFormatMajorVersion uint16
	// BinaryFormatMinorVersion is the MMDB binary format minor version.
	BinaryFormatMinorVersion uint16
	// BuildEpoch is the Unix timestamp in seconds when the database was built.
	BuildEpoch uint64
	// DatabaseType identifies the schema/kind of records stored in the database.
	DatabaseType string
	// Description maps locale tags to human-readable database descriptions.
	Description map[string]string
	// IPVersion is 4 for IPv4-only databases or 6 for IPv6 (dual-stack) databases.
	IPVersion uint16
	// Languages lists locale tags present in the database records.
	Languages []string
	// NodeByteSize is the byte width of one search tree node (record_size / 4).
	NodeByteSize uint32
	// NodeCount is the number of nodes in the binary search tree.
	NodeCount uint32
	// RecordSize is the bit width of a single search tree record (24, 28, or 32).
	RecordSize uint16
	// SearchTreeSize is the total byte length of the search tree (node_count * node_byte_size).
	SearchTreeSize uint64
}

func (m Metadata) clone() Metadata {
	cp := m
	if m.Languages == nil {
		cp.Languages = []string{}
	} else {
		cp.Languages = slices.Clone(m.Languages)
	}
	if m.Description == nil {
		cp.Description = map[string]string{}
	} else {
		cp.Description = maps.Clone(m.Description)
	}
	return cp
}

// findMetadataMarker scans at most the trailing 128 KiB of data for the last
// occurrence of the 14-byte metadata marker. It returns the byte offset of the
// marker start.
func findMetadataMarker(data []byte) (int, error) {
	if len(data) < len(metadataMarker) {
		return 0, invalidDB("file too small to contain metadata marker")
	}
	windowStart := 0
	if len(data) > metadataMaxSearchBytes {
		windowStart = len(data) - metadataMaxSearchBytes
	}
	idx := bytes.LastIndex(data[windowStart:], metadataMarker)
	if idx < 0 {
		return 0, invalidDB("metadata marker not found in trailing 128 KiB")
	}
	return windowStart + idx, nil
}

func parseMetadata(data []byte, markerOffset int, cfg Config) (Metadata, error) {
	metaStart := markerOffset + len(metadataMarker)
	if metaStart >= len(data) {
		return Metadata{}, invalidDB("empty metadata section")
	}

	dec := newDecoder(data[metaStart:], cfg, true)
	root, err := dec.decodeRoot(0)
	if err != nil {
		return Metadata{}, err
	}
	fields, ok := root.AsMap()
	if !ok {
		return Metadata{}, invalidDB("metadata root must be a map, got %s", root.Kind())
	}

	major, err := requireMetadataUint16(fields, "binary_format_major_version")
	if err != nil {
		return Metadata{}, err
	}
	minor, err := requireMetadataUint16(fields, "binary_format_minor_version")
	if err != nil {
		return Metadata{}, err
	}
	dbType, err := requireMetadataString(fields, "database_type")
	if err != nil {
		return Metadata{}, err
	}
	ipVersion, err := requireMetadataUint16(fields, "ip_version")
	if err != nil {
		return Metadata{}, err
	}
	if ipVersion != 4 && ipVersion != 6 {
		return Metadata{}, invalidDB("metadata ip_version must be 4 or 6, got %d", ipVersion)
	}
	recordSize, err := requireMetadataUint16(fields, "record_size")
	if err != nil {
		return Metadata{}, err
	}
	if recordSize != 24 && recordSize != 28 && recordSize != 32 {
		return Metadata{}, invalidDB("metadata record_size must be 24, 28, or 32, got %d", recordSize)
	}
	nodeCount, err := requireMetadataUint32(fields, "node_count")
	if err != nil {
		return Metadata{}, err
	}
	buildEpoch, err := requireMetadataUint64(fields, "build_epoch")
	if err != nil {
		return Metadata{}, err
	}

	languages := []string{}
	if langVal, present := fields["languages"]; present {
		arr, ok := langVal.AsArray()
		if !ok {
			return Metadata{}, invalidDB("metadata languages must be an array, got %s", langVal.Kind())
		}
		languages = make([]string, len(arr))
		for i, elem := range arr {
			s, ok := elem.AsString()
			if !ok {
				return Metadata{}, invalidDB("metadata languages[%d] must be a utf8_string, got %s", i, elem.Kind())
			}
			languages[i] = s
		}
	}

	description := map[string]string{}
	if descVal, present := fields["description"]; present {
		descMap, ok := descVal.AsMap()
		if !ok {
			return Metadata{}, invalidDB("metadata description must be a map, got %s", descVal.Kind())
		}
		description = make(map[string]string, len(descMap))
		for locale, v := range descMap {
			s, ok := v.AsString()
			if !ok {
				return Metadata{}, invalidDB("metadata description[%q] must be a utf8_string, got %s", locale, v.Kind())
			}
			description[locale] = s
		}
	}

	nodeByteSize := uint32(recordSize) / 4
	searchTreeSize := uint64(nodeCount) * uint64(nodeByteSize)
	dataSectionStart := searchTreeSize + dataSectionSeparator
	if dataSectionStart < searchTreeSize || dataSectionStart > uint64(markerOffset) || dataSectionStart > uint64(math.MaxInt) {
		return Metadata{}, invalidDB("search tree size (%d) + separator exceeds metadata marker offset (%d)", searchTreeSize, markerOffset)
	}

	return Metadata{
		BinaryFormatMajorVersion: major,
		BinaryFormatMinorVersion: minor,
		BuildEpoch:               buildEpoch,
		DatabaseType:             dbType,
		Description:              description,
		IPVersion:                ipVersion,
		Languages:                languages,
		NodeByteSize:             nodeByteSize,
		NodeCount:                nodeCount,
		RecordSize:               recordSize,
		SearchTreeSize:           searchTreeSize,
	}, nil
}

func requireMetadataString(fields map[string]Value, name string) (string, error) {
	v, ok := fields[name]
	if !ok {
		return "", invalidDB("missing required metadata field %q", name)
	}
	s, ok := v.AsString()
	if !ok {
		return "", invalidDB("metadata field %q must be a utf8_string, got %s", name, v.Kind())
	}
	return s, nil
}

func requireMetadataUint64(fields map[string]Value, name string) (uint64, error) {
	v, ok := fields[name]
	if !ok {
		return 0, invalidDB("missing required metadata field %q", name)
	}
	switch v.kind {
	case KindUint16, KindUint32, KindUint64:
		return v.num, nil
	case KindUint128:
		if v.u128.hi != 0 {
			return 0, invalidDB("metadata field %q overflows uint64", name)
		}
		return v.u128.lo, nil
	default:
		return 0, invalidDB("metadata field %q must be an unsigned integer, got %s", name, v.Kind())
	}
}

func requireMetadataUint32(fields map[string]Value, name string) (uint32, error) {
	n, err := requireMetadataUint64(fields, name)
	if err != nil {
		return 0, err
	}
	if n > math.MaxUint32 {
		return 0, invalidDB("metadata field %q overflows uint32", name)
	}
	return uint32(n), nil
}

func requireMetadataUint16(fields map[string]Value, name string) (uint16, error) {
	n, err := requireMetadataUint64(fields, name)
	if err != nil {
		return 0, err
	}
	if n > math.MaxUint16 {
		return 0, invalidDB("metadata field %q overflows uint16", name)
	}
	return uint16(n), nil
}
