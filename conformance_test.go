package mmdb_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-mmdb"
)

type conformanceManifest struct {
	FormatVersion int            `json:"format_version"`
	DBs           []string       `json:"dbs"`
	Files         map[string]int `json:"files"`
	TotalCases    int            `json:"total_cases"`
}

type conformanceGroupFile struct {
	Group string            `json:"group"`
	Cases []conformanceCase `json:"cases"`
}

type conformanceCase struct {
	ID          string              `json:"id"`
	Ability     string              `json:"ability"`
	Op          string              `json:"op"`
	DB          string              `json:"db"`
	IP          string              `json:"ip"`
	ErrorIP     string              `json:"error_ip"`
	OKIP        string              `json:"ok_ip"`
	BytesFields []string            `json:"bytes_fields"`
	Expected    conformanceExpected `json:"expected"`
	Notes       string              `json:"notes"`
}

type conformanceExpected struct {
	Status        string          `json:"status"`
	Metadata      *expectedMeta   `json:"metadata"`
	Record        json.RawMessage `json:"record"`
	PrefixLen     *int            `json:"prefix_len"`
	Summary       json.RawMessage `json:"summary"`
	ErrorClass    string          `json:"error_class"`
	ErrorCategory string          `json:"error_category"`
	Message       string          `json:"message"`
	FirstError    *expectedError  `json:"first_error"`
	SecondSummary json.RawMessage `json:"second_summary"`
}

type expectedError struct {
	Status        string `json:"status"`
	ErrorClass    string `json:"error_class"`
	ErrorCategory string `json:"error_category"`
	Message       string `json:"message"`
}

// expectedMeta holds a fixture's metadata. Its integers are wider than the reader's, and its two
// containers stay raw, because the differences fixtures record what PHP makes of values outside
// the format's types.
type expectedMeta struct {
	BinaryFormatMajorVersion uint64          `json:"binary_format_major_version"`
	BinaryFormatMinorVersion uint64          `json:"binary_format_minor_version"`
	BuildEpoch               string          `json:"build_epoch"`
	DatabaseType             string          `json:"database_type"`
	Description              json.RawMessage `json:"description"`
	IPVersion                uint64          `json:"ip_version"`
	Languages                json.RawMessage `json:"languages"`
	NodeByteSize             uint64          `json:"node_byte_size"`
	NodeCount                uint64          `json:"node_count"`
	RecordSize               uint64          `json:"record_size"`
	SearchTreeSize           uint64          `json:"search_tree_size"`
}

func conformanceDir() string {
	return filepath.Join("testdata", "conformance")
}

func conformanceDBPath(name string) string {
	return filepath.Join(conformanceDir(), "dbs", name)
}

func TestConformanceManifest(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(conformanceDir(), "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var m conformanceManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if m.FormatVersion != 1 {
		t.Fatalf("unexpected format_version %d", m.FormatVersion)
	}
	sum := 0
	for file, wantCount := range m.Files {
		groupRaw, err := os.ReadFile(filepath.Join(conformanceDir(), file))
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		var gf conformanceGroupFile
		if err := json.Unmarshal(groupRaw, &gf); err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		if len(gf.Cases) != wantCount {
			t.Fatalf("%s: got %d cases, manifest says %d", file, len(gf.Cases), wantCount)
		}
		sum += len(gf.Cases)
	}
	if sum != m.TotalCases {
		t.Fatalf("total cases mismatch: counted %d, manifest says %d", sum, m.TotalCases)
	}
}

// differencesFile holds the inputs PHP accepts, or answers by reading past the end of the data
// section, and that the port refuses. TestConformanceDifferences runs it against the port's own
// behaviour instead of the fixture's.
const differencesFile = "differences.json"

// conformanceGroupFiles lists every fixture group in the manifest except the differences.
func conformanceGroupFiles(t *testing.T) []string {
	t.Helper()
	mRaw, err := os.ReadFile(filepath.Join(conformanceDir(), "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest conformanceManifest
	if err := json.Unmarshal(mRaw, &manifest); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if _, ok := manifest.Files[differencesFile]; !ok {
		t.Fatalf("the manifest has no %s group", differencesFile)
	}
	files := make([]string, 0, len(manifest.Files))
	for file := range manifest.Files {
		if file != differencesFile {
			files = append(files, file)
		}
	}
	sort.Strings(files)
	return files
}

func TestConformanceFixtures(t *testing.T) {
	files := conformanceGroupFiles(t)

	totalExecuted := 0
	for _, file := range files {
		raw, err := os.ReadFile(filepath.Join(conformanceDir(), file))
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		var gf conformanceGroupFile
		if err := json.Unmarshal(raw, &gf); err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}

		t.Run(gf.Group, func(t *testing.T) {
			for _, tc := range gf.Cases {
				totalExecuted++
				t.Run(tc.ID, func(t *testing.T) {
					runConformanceCase(t, tc)
				})
			}
		})
	}

	var manifest conformanceManifest
	mRaw, err := os.ReadFile(filepath.Join(conformanceDir(), "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if err := json.Unmarshal(mRaw, &manifest); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if want := manifest.TotalCases - manifest.Files[differencesFile]; totalExecuted != want {
		t.Fatalf("expected %d compared conformance cases from manifest, ran %d", want, totalExecuted)
	}
}

// openRejected lists the differences.json cases whose database PHP opens and the port refuses.
var openRejected = []string{
	"diff-major-version-above-16-bit",
	"diff-build-epoch-above-64-bit",
	"diff-node-count-above-32-bit",
	"diff-tree-larger-than-file",
	"diff-languages-as-map",
	"diff-description-as-array",
	"diff-database-type-as-bytes",
	"diff-database-type-invalid-utf8",
	"diff-description-bytes-value",
	"diff-duplicate-metadata-key",
	"diff-duplicate-description-key",
}

// lookupRejected lists the differences.json cases PHP answers with a value, where the port opens
// the database and refuses the lookup.
var lookupRejected = []string{
	"diff-string-invalid-utf8",
	"diff-bytes-map-key",
	"diff-bytes-map-key-pointer",
	"diff-boolean-size-2",
	"diff-boolean-size-extended",
	"diff-uint16-three-bytes",
	"diff-uint16-eight-bytes",
	"diff-uint32-five-bytes",
	"diff-uint64-sixteen-bytes",
	"diff-truncated-map-value",
	"diff-truncated-uint16",
	"diff-truncated-string",
	"diff-pointer-into-metadata",
}

// TestConformanceDifferences checks every differences.json case: PHP's fixture says "ok" and
// the port refuses the input for the recorded reason. The README's "Differences from PHP" and
// the diverged rows in parity.toml list them.
func TestConformanceDifferences(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(conformanceDir(), differencesFile))
	if err != nil {
		t.Fatalf("read %s: %v", differencesFile, err)
	}
	var gf conformanceGroupFile
	if err := json.Unmarshal(raw, &gf); err != nil {
		t.Fatalf("parse %s: %v", differencesFile, err)
	}
	if len(gf.Cases) == 0 {
		t.Fatalf("%s has no cases", differencesFile)
	}

	for _, tc := range gf.Cases {
		isOpen, isLookup := slices.Contains(openRejected, tc.ID), slices.Contains(lookupRejected, tc.ID)
		if isOpen == isLookup {
			t.Fatalf("case %s: record exactly one port behaviour for this difference", tc.ID)
		}
		if tc.Expected.Status != "ok" {
			t.Fatalf("case %s: PHP now refuses this input; move it to errors_and_limits.json and drop the difference", tc.ID)
		}
		t.Run(tc.ID, func(t *testing.T) {
			dbPath := conformanceDBPath(tc.DB)
			if isOpen {
				if tc.Op != "open_and_metadata" && tc.Op != "open_and_metadata_type_hex" {
					t.Fatalf("case %s: an open difference opens the database in PHP (op %q)", tc.ID, tc.Op)
				}
				fileBytes, err := os.ReadFile(dbPath)
				if err != nil {
					t.Fatal(err)
				}
				for name, open := range map[string]func() (*mmdb.Reader, error){
					"Open":      func() (*mmdb.Reader, error) { return mmdb.Open(dbPath) },
					"OpenBytes": func() (*mmdb.Reader, error) { return mmdb.OpenBytes(fileBytes) },
				} {
					r, err := open()
					if err == nil {
						_ = r.Close()
						t.Fatalf("case %s: %s must refuse this database", tc.ID, name)
					}
					assertRefusedAsInvalid(t, tc.ID, err)
				}
				return
			}
			if tc.Op != "get" {
				t.Fatalf("case %s: a lookup difference decodes a value in PHP (op %q)", tc.ID, tc.Op)
			}
			r, err := mmdb.Open(dbPath)
			if err != nil {
				t.Fatalf("case %s: the port must open it: %v", tc.ID, err)
			}
			defer func() { _ = r.Close() }()
			_, _, err = r.Get(tc.IP)
			assertRefusedAsInvalid(t, tc.ID, err)
		})
	}
	for _, id := range slices.Concat(openRejected, lookupRejected) {
		if !slices.ContainsFunc(gf.Cases, func(tc conformanceCase) bool { return tc.ID == id }) {
			t.Fatalf("%s is recorded as a difference but has no fixture", id)
		}
	}
}

// assertRefusedAsInvalid requires the port's answer to a difference: the database or the lookup is
// invalid, not over a limit and not a hidden panic.
func assertRefusedAsInvalid(t *testing.T, id string, err error) {
	t.Helper()
	if !errors.Is(err, mmdb.ErrInvalidDatabase) || errors.Is(err, mmdb.ErrLimitExceeded) {
		t.Fatalf("case %s: expected ErrInvalidDatabase, got %v", id, err)
	}
}

func runConformanceCase(t *testing.T, tc conformanceCase) {
	t.Helper()
	dbPath := conformanceDBPath(tc.DB)

	switch tc.Op {
	case "open_missing_file":
		_, err := mmdb.Open(dbPath)
		if err == nil {
			t.Fatalf("expected error opening missing file %s", dbPath)
		}
		if !errors.Is(err, mmdb.ErrIO) || !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected ErrIO wrapping os.ErrNotExist, got %v", err)
		}

	case "open_directory":
		_, err := mmdb.Open(dbPath)
		if err == nil {
			t.Fatalf("expected error opening directory %s", dbPath)
		}
		if !errors.Is(err, mmdb.ErrInvalidDatabase) {
			t.Fatalf("expected ErrInvalidDatabase for directory, got %v", err)
		}

	case "open_and_metadata":
		// Verify both Open and OpenBytes produce identical results.
		rFile, errFile := mmdb.Open(dbPath)
		raw, readErr := os.ReadFile(dbPath)
		if readErr != nil {
			t.Fatalf("read db bytes %s: %v", dbPath, readErr)
		}
		rBytes, errBytes := mmdb.OpenBytes(raw)

		if tc.Expected.Status == "error" {
			assertConformanceError(t, tc.Expected.ErrorCategory, tc.Expected.Message, errFile)
			assertConformanceError(t, tc.Expected.ErrorCategory, tc.Expected.Message, errBytes)
			return
		}
		if errFile != nil {
			t.Fatalf("Open(%s): %v", dbPath, errFile)
		}
		defer func() { _ = rFile.Close() }()
		if errBytes != nil {
			t.Fatalf("OpenBytes(%s): %v", dbPath, errBytes)
		}
		defer func() { _ = rBytes.Close() }()

		metaFile, err := rFile.Metadata()
		if err != nil {
			t.Fatalf("Metadata() from Open: %v", err)
		}
		metaBytes, err := rBytes.Metadata()
		if err != nil {
			t.Fatalf("Metadata() from OpenBytes: %v", err)
		}
		assertExpectedMetadata(t, *tc.Expected.Metadata, metaFile)
		assertExpectedMetadata(t, *tc.Expected.Metadata, metaBytes)

	case "close_then_get":
		r := mustOpenBoth(t, dbPath)
		if err := r.Close(); err != nil {
			t.Fatalf("Close(): %v", err)
		}
		_, _, err := r.Get(tc.IP)
		if !errors.Is(err, mmdb.ErrClosed) {
			t.Fatalf("expected ErrClosed on Get after Close, got %v", err)
		}
		_, _, _, err = r.GetWithPrefixLen(tc.IP)
		if !errors.Is(err, mmdb.ErrClosed) {
			t.Fatalf("expected ErrClosed on GetWithPrefixLen after Close, got %v", err)
		}

	case "close_then_metadata":
		r := mustOpenBoth(t, dbPath)
		if err := r.Close(); err != nil {
			t.Fatalf("Close(): %v", err)
		}
		_, err := r.Metadata()
		if !errors.Is(err, mmdb.ErrClosed) {
			t.Fatalf("expected ErrClosed on Metadata after Close, got %v", err)
		}

	case "double_close":
		r := mustOpenBoth(t, dbPath)
		if err := r.Close(); err != nil {
			t.Fatalf("first Close(): %v", err)
		}
		if err := r.Close(); !errors.Is(err, mmdb.ErrClosed) {
			t.Fatalf("expected ErrClosed on second Close, got %v", err)
		}

	case "get":
		r := mustOpenBoth(t, dbPath)
		defer func() { _ = r.Close() }()
		val, found, err := r.Get(tc.IP)
		if tc.Expected.Status == "error" {
			assertConformanceError(t, tc.Expected.ErrorCategory, tc.Expected.Message, err)
			return
		}
		if err != nil {
			t.Fatalf("Get(%q): %v", tc.IP, err)
		}
		assertConformanceRecord(t, tc.Expected.Record, val, found, tc.BytesFields)

		// Also verify GetAddr matches when IP is valid.
		addr, parseErr := netip.ParseAddr(tc.IP)
		if parseErr != nil {
			t.Fatalf("ParseAddr(%q): %v", tc.IP, parseErr)
		}
		valAddr, foundAddr, errAddr := r.GetAddr(addr)
		if errAddr != nil {
			t.Fatalf("GetAddr(%s): %v", addr, errAddr)
		}
		assertConformanceRecord(t, tc.Expected.Record, valAddr, foundAddr, tc.BytesFields)

	case "get_with_prefix_len":
		r := mustOpenBoth(t, dbPath)
		defer func() { _ = r.Close() }()
		val, found, prefixLen, err := r.GetWithPrefixLen(tc.IP)
		if tc.Expected.Status == "error" {
			assertConformanceError(t, tc.Expected.ErrorCategory, tc.Expected.Message, err)
			return
		}
		if err != nil {
			t.Fatalf("GetWithPrefixLen(%q): %v", tc.IP, err)
		}
		if tc.Expected.PrefixLen != nil && prefixLen != *tc.Expected.PrefixLen {
			t.Fatalf("prefix_len for %s: got %d, want %d", tc.IP, prefixLen, *tc.Expected.PrefixLen)
		}
		assertConformanceRecord(t, tc.Expected.Record, val, found, tc.BytesFields)

		// Also verify GetAddrWithPrefixLen produces identical result.
		addr, parseErr := netip.ParseAddr(tc.IP)
		if parseErr != nil {
			t.Fatalf("ParseAddr(%q): %v", tc.IP, parseErr)
		}
		valAddr, foundAddr, prefixAddr, errAddr := r.GetAddrWithPrefixLen(addr)
		if errAddr != nil {
			t.Fatalf("GetAddrWithPrefixLen(%s): %v", addr, errAddr)
		}
		if prefixAddr != prefixLen {
			t.Fatalf("GetAddrWithPrefixLen prefix_len %d != GetWithPrefixLen %d", prefixAddr, prefixLen)
		}
		assertConformanceRecord(t, tc.Expected.Record, valAddr, foundAddr, tc.BytesFields)

	case "get_extended_sizes_summary":
		r := mustOpenBoth(t, dbPath)
		defer func() { _ = r.Close() }()
		val, found, err := r.Get(tc.IP)
		if err != nil || !found {
			t.Fatalf("Get(%q): found=%v err=%v", tc.IP, found, err)
		}
		var want map[string]any
		if err := json.Unmarshal(tc.Expected.Summary, &want); err != nil {
			t.Fatalf("unmarshal summary: %v", err)
		}
		arr32, _ := val.Get("arr_32")
		arrSlice, ok := arr32.AsArray()
		if !ok {
			t.Fatalf("arr_32 is not an array")
		}
		first, _ := arrSlice[0].AsUint16()
		last, _ := arrSlice[len(arrSlice)-1].AsUint16()

		b300Val, _ := val.Get("bytes_300")
		b300, ok := b300Val.AsBytes()
		if !ok {
			t.Fatalf("bytes_300 is not bytes")
		}
		b300Sum := sha256.Sum256(b300)

		map30Val, _ := val.Get("map_30")
		map30, ok := map30Val.AsMap()
		if !ok {
			t.Fatalf("map_30 is not a map")
		}
		k00, _ := map30["k00"].AsUint16()
		k29, _ := map30["k29"].AsUint16()

		s28, _ := mustGetString(t, val, "str_28")
		s29, _ := mustGetString(t, val, "str_29")
		s284, _ := mustGetString(t, val, "str_284")
		s285, _ := mustGetString(t, val, "str_285")
		s65821, _ := mustGetString(t, val, "str_65821")
		s65821Sum := sha256.Sum256([]byte(s65821))

		got := map[string]any{
			"arr_32_len":       float64(len(arrSlice)),
			"arr_32_first":     float64(first),
			"arr_32_last":      float64(last),
			"bytes_300_len":    float64(len(b300)),
			"bytes_300_sha256": hex.EncodeToString(b300Sum[:]),
			"map_30_len":       float64(len(map30)),
			"map_30_k00":       float64(k00),
			"map_30_k29":       float64(k29),
			"str_28_len":       float64(len(s28)),
			"str_29_len":       float64(len(s29)),
			"str_284_len":      float64(len(s284)),
			"str_285_len":      float64(len(s285)),
			"str_65821_len":    float64(len(s65821)),
			"str_65821_sha256": hex.EncodeToString(s65821Sum[:]),
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("extended sizes summary mismatch:\ngot:  %#v\nwant: %#v", got, want)
		}

	case "get_map_summary":
		r := mustOpenBoth(t, dbPath)
		defer func() { _ = r.Close() }()
		val, found, err := r.Get(tc.IP)
		if err != nil || !found {
			t.Fatalf("Get(%s): found=%v err=%v", tc.IP, found, err)
		}
		record, ok := val.AsMap()
		if !ok {
			t.Fatalf("record is a %s, want a map", val.Kind())
		}
		var summary struct {
			Len        int    `json:"len"`
			FirstKey   string `json:"first_key"`
			FirstValue uint16 `json:"first_value"`
			LastKey    string `json:"last_key"`
			LastValue  uint16 `json:"last_value"`
		}
		if err := json.Unmarshal(tc.Expected.Summary, &summary); err != nil {
			t.Fatalf("parse summary %s: %v", tc.Expected.Summary, err)
		}
		if len(record) != summary.Len {
			t.Fatalf("map length %d, want %d", len(record), summary.Len)
		}
		for key, want := range map[string]uint16{summary.FirstKey: summary.FirstValue, summary.LastKey: summary.LastValue} {
			got, ok := record[key]
			if !ok {
				t.Fatalf("map has no key %q", key)
			}
			if value, _ := got.AsUint16(); value != want {
				t.Fatalf("map[%q] = %d, want %d", key, value, want)
			}
		}

	case "get_nested_array_depth":
		r := mustOpenBoth(t, dbPath)
		defer func() { _ = r.Close() }()
		val, found, err := r.Get(tc.IP)
		if err != nil || !found {
			t.Fatalf("Get(%q): found=%v err=%v", tc.IP, found, err)
		}
		var want struct {
			ArrayDepth int `json:"array_depth"`
			Leaf       int `json:"leaf"`
		}
		if err := json.Unmarshal(tc.Expected.Summary, &want); err != nil {
			t.Fatalf("unmarshal summary: %v", err)
		}
		depth := 0
		cur := val
		for cur.Kind() == mmdb.KindArray {
			arr, _ := cur.AsArray()
			if len(arr) != 1 {
				t.Fatalf("expected single-element array at depth %d, got %d", depth, len(arr))
			}
			depth++
			cur = arr[0]
		}
		leafVal := int(valueAsUint64OrFail(t, cur))
		if depth != want.ArrayDepth || leafVal != want.Leaf {
			t.Fatalf("nested depth/leaf mismatch: got (%d, %d), want (%d, %d)", depth, leafVal, want.ArrayDepth, want.Leaf)
		}

	case "get_array_limit_ok":
		r := mustOpenBoth(t, dbPath)
		defer func() { _ = r.Close() }()
		var want struct {
			FirstLen  int  `json:"first_len"`
			SecondLen int  `json:"second_len"`
			Equal     bool `json:"equal"`
			FirstElem int  `json:"first_elem"`
			LastElem  int  `json:"last_elem"`
		}
		if err := json.Unmarshal(tc.Expected.Summary, &want); err != nil {
			t.Fatalf("unmarshal summary: %v", err)
		}
		v1, found1, err := r.Get(tc.IP)
		if err != nil || !found1 {
			t.Fatalf("first Get(%q): found=%v err=%v", tc.IP, found1, err)
		}
		v2, found2, err := r.Get(tc.IP)
		if err != nil || !found2 {
			t.Fatalf("second Get(%q): found=%v err=%v", tc.IP, found2, err)
		}
		a1, _ := v1.AsArray()
		a2, _ := v2.AsArray()
		if len(a1) != want.FirstLen || len(a2) != want.SecondLen {
			t.Fatalf("array lengths (%d, %d) != want (%d, %d)", len(a1), len(a2), want.FirstLen, want.SecondLen)
		}
		if gotFirst := int(valueAsUint64OrFail(t, a1[0])); gotFirst != want.FirstElem {
			t.Fatalf("first_elem %d != %d", gotFirst, want.FirstElem)
		}
		if gotLast := int(valueAsUint64OrFail(t, a1[len(a1)-1])); gotLast != want.LastElem {
			t.Fatalf("last_elem %d != %d", gotLast, want.LastElem)
		}
		if want.Equal && !reflect.DeepEqual(a1, a2) {
			t.Fatalf("expected equal arrays on repeated lookup")
		}

	case "error_then_array_limit_ok":
		r := mustOpenBoth(t, dbPath)
		defer func() { _ = r.Close() }()
		_, _, err := r.Get(tc.ErrorIP)
		assertConformanceError(t, tc.Expected.FirstError.ErrorCategory, tc.Expected.FirstError.Message, err)
		val, found, err := r.Get(tc.OKIP)
		if err != nil || !found {
			t.Fatalf("second Get(%q): found=%v err=%v", tc.OKIP, found, err)
		}
		var want struct {
			Len       int `json:"len"`
			FirstElem int `json:"first_elem"`
			LastElem  int `json:"last_elem"`
		}
		if err := json.Unmarshal(tc.Expected.SecondSummary, &want); err != nil {
			t.Fatalf("unmarshal second_summary: %v", err)
		}
		arr, _ := val.AsArray()
		if len(arr) != want.Len {
			t.Fatalf("len %d != %d", len(arr), want.Len)
		}
		if int(valueAsUint64OrFail(t, arr[0])) != want.FirstElem || int(valueAsUint64OrFail(t, arr[len(arr)-1])) != want.LastElem {
			t.Fatalf("unexpected elements after reset")
		}

	case "get_payload_limit_ok":
		r := mustOpenBoth(t, dbPath)
		defer func() { _ = r.Close() }()
		val, found, err := r.Get(tc.IP)
		if err != nil || !found {
			t.Fatalf("Get(%q): found=%v err=%v", tc.IP, found, err)
		}
		var want struct {
			ArrayLen   int `json:"array_len"`
			TotalBytes int `json:"total_bytes"`
			FirstLen   int `json:"first_len"`
			LastLen    int `json:"last_len"`
		}
		if err := json.Unmarshal(tc.Expected.Summary, &want); err != nil {
			t.Fatalf("unmarshal summary: %v", err)
		}
		arr, _ := val.AsArray()
		total := 0
		for _, elem := range arr {
			s, ok := elem.AsString()
			if !ok {
				t.Fatalf("expected string element, got %s", elem.Kind())
			}
			total += len(s)
		}
		firstStr, _ := arr[0].AsString()
		lastStr, _ := arr[len(arr)-1].AsString()
		if len(arr) != want.ArrayLen || total != want.TotalBytes || len(firstStr) != want.FirstLen || len(lastStr) != want.LastLen {
			t.Fatalf("payload summary mismatch: len=%d total=%d first=%d last=%d want=%+v", len(arr), total, len(firstStr), len(lastStr), want)
		}

	case "error_then_payload_limit_ok":
		r := mustOpenBoth(t, dbPath)
		defer func() { _ = r.Close() }()
		_, _, err := r.Get(tc.ErrorIP)
		assertConformanceError(t, tc.Expected.FirstError.ErrorCategory, tc.Expected.FirstError.Message, err)
		val, found, err := r.Get(tc.OKIP)
		if err != nil || !found {
			t.Fatalf("second Get(%q): found=%v err=%v", tc.OKIP, found, err)
		}
		var want struct {
			ArrayLen   int `json:"array_len"`
			TotalBytes int `json:"total_bytes"`
		}
		if err := json.Unmarshal(tc.Expected.SecondSummary, &want); err != nil {
			t.Fatalf("unmarshal second_summary: %v", err)
		}
		arr, _ := val.AsArray()
		total := 0
		for _, elem := range arr {
			s, _ := elem.AsString()
			total += len(s)
		}
		if len(arr) != want.ArrayLen || total != want.TotalBytes {
			t.Fatalf("payload summary after reset mismatch: len=%d total=%d want=%+v", len(arr), total, want)
		}

	default:
		t.Fatalf("unhandled conformance op %q", tc.Op)
	}
}

func mustOpenBoth(t *testing.T, path string) *mmdb.Reader {
	t.Helper()
	r, err := mmdb.Open(path)
	if err != nil {
		t.Fatalf("Open(%s): %v", path, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", path, err)
	}
	rb, err := mmdb.OpenBytes(raw)
	if err != nil {
		t.Fatalf("OpenBytes(%s): %v", path, err)
	}
	_ = rb.Close()
	return r
}

func assertExpectedMetadata(t *testing.T, want expectedMeta, got mmdb.Metadata) {
	t.Helper()
	wantEpoch, err := strconv.ParseUint(want.BuildEpoch, 10, 64)
	if err != nil {
		t.Fatalf("parse build_epoch %q: %v", want.BuildEpoch, err)
	}
	var wantLanguages []string
	var wantDescription map[string]string
	if err := json.Unmarshal(want.Languages, &wantLanguages); err != nil {
		t.Fatalf("parse fixture languages %s: %v", want.Languages, err)
	}
	if err := json.Unmarshal(want.Description, &wantDescription); err != nil {
		t.Fatalf("parse fixture description %s: %v", want.Description, err)
	}
	if uint64(got.BinaryFormatMajorVersion) != want.BinaryFormatMajorVersion ||
		uint64(got.BinaryFormatMinorVersion) != want.BinaryFormatMinorVersion ||
		got.BuildEpoch != wantEpoch ||
		got.DatabaseType != want.DatabaseType ||
		uint64(got.IPVersion) != want.IPVersion ||
		uint64(got.NodeByteSize) != want.NodeByteSize ||
		uint64(got.NodeCount) != want.NodeCount ||
		uint64(got.RecordSize) != want.RecordSize ||
		got.SearchTreeSize != want.SearchTreeSize ||
		!slices.Equal(got.Languages, wantLanguages) ||
		!reflect.DeepEqual(got.Description, wantDescription) {
		t.Fatalf("metadata mismatch:\ngot:  %+v\nwant: %+v", got, want)
	}
}

func assertConformanceError(t *testing.T, category, phpMsg string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error (category=%q, php=%q), got nil", category, phpMsg)
	}
	// A panic the reader turned into an error would pass as an invalid database.
	if strings.Contains(err.Error(), "recovered internal panic") {
		t.Fatalf("the reader panicked on this input; the error hides it: %v", err)
	}
	switch category {
	case "invalid_database":
		if !errors.Is(err, mmdb.ErrInvalidDatabase) {
			t.Fatalf("expected ErrInvalidDatabase for php=%q, got %v", phpMsg, err)
		}
		if strings.Contains(phpMsg, "exceeds the maximum") {
			if !errors.Is(err, mmdb.ErrLimitExceeded) {
				t.Fatalf("expected ErrLimitExceeded alongside ErrInvalidDatabase for php=%q, got %v", phpMsg, err)
			}
		}
	case "closed_reader":
		if !errors.Is(err, mmdb.ErrClosed) {
			t.Fatalf("expected ErrClosed, got %v", err)
		}
	case "invalid_argument":
		if strings.Contains(phpMsg, "IPv6 address in an IPv4-only database") {
			if !errors.Is(err, mmdb.ErrIPv6InIPv4Database) {
				t.Fatalf("expected ErrIPv6InIPv4Database, got %v", err)
			}
		} else if strings.Contains(phpMsg, "is not a valid IP address") {
			if !errors.Is(err, mmdb.ErrInvalidIP) {
				t.Fatalf("expected ErrInvalidIP, got %v", err)
			}
		} else if strings.Contains(phpMsg, "does not exist") {
			if !errors.Is(err, mmdb.ErrIO) {
				t.Fatalf("expected ErrIO, got %v", err)
			}
		}
	default:
		t.Fatalf("unknown error category %q (err=%v)", category, err)
	}
}

func assertConformanceRecord(t *testing.T, rawExpected json.RawMessage, val mmdb.Value, found bool, bytesFields []string) {
	t.Helper()
	trimmed := bytes.TrimSpace(rawExpected)
	if string(trimmed) == "null" {
		if found || val.IsValid() {
			t.Fatalf("expected not-found (null), got found=%v val=%v", found, val.Any())
		}
		return
	}
	if !found || !val.IsValid() {
		t.Fatalf("expected record %s, got not-found", string(trimmed))
	}

	var want any
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&want); err != nil {
		t.Fatalf("decode expected JSON: %v", err)
	}

	bytesFieldSet := make(map[string]bool, len(bytesFields))
	for _, f := range bytesFields {
		bytesFieldSet[f] = true
	}
	got := encodeValueForFixture(val, bytesFieldSet, "")
	if !fixtureValuesEqual(got, want) {
		gotJSON, _ := json.MarshalIndent(got, "", "  ")
		t.Fatalf("record mismatch:\ngot:\n%s\nwant:\n%s", string(gotJSON), string(trimmed))
	}
}

func encodeValueForFixture(v mmdb.Value, bytesFields map[string]bool, fieldName string) any {
	switch v.Kind() {
	case mmdb.KindUTF8String:
		s, _ := v.AsString()
		return s
	case mmdb.KindBytes:
		b, _ := v.AsBytes()
		if bytesFields[fieldName] {
			return map[string]any{"$bytes_hex": hex.EncodeToString(b)}
		}
		return string(b)
	case mmdb.KindDouble:
		f, _ := v.AsFloat64()
		return encodeFloatForFixture(f)
	case mmdb.KindFloat:
		f, _ := v.AsFloat32()
		return encodeFloatForFixture(float64(f))
	case mmdb.KindUint16:
		n, _ := v.AsUint16()
		return json.Number(strconv.FormatUint(uint64(n), 10))
	case mmdb.KindUint32:
		n, _ := v.AsUint32()
		return json.Number(strconv.FormatUint(uint64(n), 10))
	case mmdb.KindInt32:
		n, _ := v.AsInt32()
		return json.Number(strconv.FormatInt(int64(n), 10))
	case mmdb.KindUint64:
		n, _ := v.AsUint64()
		if n > math.MaxInt64 {
			return strconv.FormatUint(n, 10)
		}
		return json.Number(strconv.FormatUint(n, 10))
	case mmdb.KindUint128:
		u, _ := v.AsUint128()
		if u.High() == 0 && u.Low() <= math.MaxInt64 {
			return json.Number(strconv.FormatUint(u.Low(), 10))
		}
		return u.String()
	case mmdb.KindBool:
		b, _ := v.AsBool()
		return b
	case mmdb.KindArray:
		arr, _ := v.AsArray()
		out := make([]any, len(arr))
		for i, elem := range arr {
			out[i] = encodeValueForFixture(elem, bytesFields, "")
		}
		return out
	case mmdb.KindMap:
		m, _ := v.AsMap()
		if len(m) == 0 {
			// PHP serializes empty associative arrays as JSON [].
			return []any{}
		}
		out := make(map[string]any, len(m))
		for k, mv := range m {
			out[k] = encodeValueForFixture(mv, bytesFields, k)
		}
		return out
	default:
		return nil
	}
}

func encodeFloatForFixture(f float64) any {
	if math.IsInf(f, 1) {
		return map[string]any{"$float": "Inf"}
	}
	if math.IsInf(f, -1) {
		return map[string]any{"$float": "-Inf"}
	}
	if math.IsNaN(f) {
		return map[string]any{"$float": "NaN"}
	}
	return json.Number(strconv.FormatFloat(f, 'g', -1, 64))
}

func fixtureValuesEqual(a, b any) bool {
	switch av := a.(type) {
	case json.Number:
		bv, ok := b.(json.Number)
		if !ok {
			return false
		}
		if av == bv {
			return true
		}
		af, aerr := av.Float64()
		bf, berr := bv.Float64()
		if aerr != nil || berr != nil {
			return false
		}
		return math.Abs(af-bf) <= 1e-12*math.Max(1, math.Abs(bf))
	case []any:
		bv, ok := b.([]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if !fixtureValuesEqual(av[i], bv[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for k, val := range av {
			bval, exists := bv[k]
			if !exists || !fixtureValuesEqual(val, bval) {
				return false
			}
		}
		return true
	default:
		return reflect.DeepEqual(a, b)
	}
}

func mustGetString(t *testing.T, v mmdb.Value, key string) (string, bool) {
	t.Helper()
	fv, ok := v.Get(key)
	if !ok {
		t.Fatalf("missing key %q", key)
	}
	s, ok := fv.AsString()
	if !ok {
		t.Fatalf("key %q is %s, want utf8_string", key, fv.Kind())
	}
	return s, true
}

func valueAsUint64OrFail(t *testing.T, v mmdb.Value) uint64 {
	t.Helper()
	switch v.Kind() {
	case mmdb.KindUint16:
		n, _ := v.AsUint16()
		return uint64(n)
	case mmdb.KindUint32:
		n, _ := v.AsUint32()
		return uint64(n)
	case mmdb.KindUint64:
		n, _ := v.AsUint64()
		return n
	case mmdb.KindInt32:
		n, _ := v.AsInt32()
		return uint64(n)
	default:
		t.Fatalf("unexpected integer kind %s (%s)", v.Kind(), fmt.Sprint(v.Any()))
		return 0
	}
}
