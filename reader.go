package mmdb

import (
	"fmt"
	"io"
	"math"
	"net/netip"
	"sync/atomic"
)

type readerState struct {
	data        []byte
	searchTree  []byte
	dataSection []byte
	meta        Metadata
	ipv4Start   uint32
	cfg         Config
}

// Reader reads records and metadata from a MaxMind DB (.mmdb) v2 binary
// database (PHP: MaxMind\Db\Reader).
//
// Reader holds an immutable in-memory copy of the database and uses per-call
// decoder budgets, so it is safe for concurrent and reentrant use from multiple
// goroutines. Call [Reader.Close] to release the backing buffer when finished.
type Reader struct {
	state atomic.Pointer[readerState]
}

// Open opens a MaxMind DB (.mmdb) file from disk, validates its metadata and
// section boundaries, and returns an immutable [Reader]
// (PHP: MaxMind\Db\Reader::__construct).
//
// Open requires path to resolve to a regular file whose size does not exceed
// [Config.MaxFileSize] (default 512 MiB). Directories and special files return
// [ErrInvalidDatabase]; missing or unreadable files return an error matching
// [ErrIO] and the underlying OS error (such as [os.ErrNotExist]).
//
// On Unix the file is opened non-blocking, so a named pipe never waits for a writer: it is
// refused at once like any other non-regular file.
func Open(path string, opts ...Option) (reader *Reader, err error) {
	defer recoverAsInvalidDB(&err)

	cfg, err := applyOptions(opts)
	if err != nil {
		return nil, err
	}

	f, err := openInput(path)
	if err != nil {
		return nil, &ioError{op: "open", path: path, err: err}
	}
	defer func() {
		_ = f.Close()
	}()

	info, err := f.Stat()
	if err != nil {
		return nil, &ioError{op: "stat", path: path, err: err}
	}
	if !info.Mode().IsRegular() {
		return nil, invalidDB("path %q is not a regular file", path)
	}
	if info.Size() > cfg.MaxFileSize {
		return nil, fileSizeLimitError(cfg.MaxFileSize, fmt.Sprintf("file size %d exceeds limit", info.Size()))
	}
	if info.Size() > int64(math.MaxInt) {
		return nil, fileSizeLimitError(int64(math.MaxInt), "file size exceeds platform address space")
	}

	// Leave space for the extra byte even at the platform limit.
	readLimit := cfg.MaxFileSize
	if readLimit > int64(math.MaxInt)-1 {
		readLimit = int64(math.MaxInt) - 1
	}
	// Read one extra byte to detect growth without reallocating on EOF.
	data := make([]byte, int(min(info.Size(), readLimit))+1)
	n, err := io.ReadFull(f, data)
	data = data[:n]
	if err == io.ErrUnexpectedEOF || err == io.EOF {
		err = nil
	} else if err == nil && int64(n) <= readLimit {
		var rest []byte
		rest, err = io.ReadAll(io.LimitReader(f, readLimit+1-int64(n)))
		data = append(data, rest...)
	}
	if err != nil {
		return nil, &ioError{op: "read", path: path, err: err}
	}
	if int64(len(data)) > cfg.MaxFileSize {
		return nil, fileSizeLimitError(cfg.MaxFileSize, "file grew past limit while reading")
	}
	return openOwnedBytes(data, cfg)
}

// OpenBytes opens a MaxMind DB (.mmdb) database directly from an in-memory byte
// slice without filesystem access (equivalent to PHP's MaxMind\Db\Reader::__construct
// on an in-memory buffer).
//
// OpenBytes copies data so callers may safely reuse or mutate the input slice
// after OpenBytes returns.
func OpenBytes(data []byte, opts ...Option) (reader *Reader, err error) {
	defer recoverAsInvalidDB(&err)

	cfg, err := applyOptions(opts)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > cfg.MaxFileSize {
		return nil, fileSizeLimitError(cfg.MaxFileSize, fmt.Sprintf("buffer size %d exceeds limit", len(data)))
	}
	buf := make([]byte, len(data))
	copy(buf, data)
	return openOwnedBytes(buf, cfg)
}

func openOwnedBytes(data []byte, cfg Config) (*Reader, error) {
	markerOffset, err := findMetadataMarker(data)
	if err != nil {
		return nil, err
	}
	meta, err := parseMetadata(data, markerOffset, cfg)
	if err != nil {
		return nil, err
	}

	searchTreeEnd := int(meta.SearchTreeSize)
	dataStart := int(meta.SearchTreeSize + dataSectionSeparator)
	searchTree := data[:searchTreeEnd]
	dataSection := data[dataStart:markerOffset]

	ipv4Start, err := computeIPv4Start(searchTree, meta)
	if err != nil {
		return nil, err
	}

	st := &readerState{
		data:        data,
		searchTree:  searchTree,
		dataSection: dataSection,
		meta:        meta,
		ipv4Start:   ipv4Start,
		cfg:         cfg,
	}
	r := &Reader{}
	r.state.Store(st)
	return r, nil
}

// Metadata returns a copy of the database metadata (PHP: MaxMind\Db\Reader::metadata).
// Calling Metadata on a closed reader returns [ErrClosed].
func (r *Reader) Metadata() (Metadata, error) {
	st := r.loadState()
	if st == nil {
		return Metadata{}, ErrClosed
	}
	return st.meta.clone(), nil
}

// Close releases the reader's backing buffer (PHP: MaxMind\Db\Reader::close).
// Calling Close on an already-closed reader returns [ErrClosed].
func (r *Reader) Close() error {
	if r == nil {
		return ErrClosed
	}
	if r.state.Swap(nil) == nil {
		return ErrClosed
	}
	return nil
}

// IsClosed reports whether the reader has been closed.
func (r *Reader) IsClosed() bool {
	return r == nil || r.state.Load() == nil
}

// Get looks up ipAddress and returns the decoded [Value] and whether a record
// was found (PHP: MaxMind\Db\Reader::get).
func (r *Reader) Get(ipAddress string) (val Value, found bool, err error) {
	val, found, _, err = r.GetWithPrefixLen(ipAddress)
	return val, found, err
}

// GetAddr looks up a parsed [netip.Addr] and returns the decoded [Value] and
// whether a record was found (PHP: MaxMind\Db\Reader::get).
func (r *Reader) GetAddr(addr netip.Addr) (val Value, found bool, err error) {
	val, found, _, err = r.GetAddrWithPrefixLen(addr)
	return val, found, err
}

// GetWithPrefixLen looks up ipAddress and returns the decoded [Value], whether
// a record was found, and the network prefix length matched in the search tree
// (PHP: MaxMind\Db\Reader::getWithPrefixLen).
//
// For IPv4 addresses (in either an IPv4 or IPv6 database), prefixLen is in
// 0..=32. For IPv6 addresses, prefixLen is in 0..=128.
func (r *Reader) GetWithPrefixLen(ipAddress string) (val Value, found bool, prefixLen int, err error) {
	defer recoverAsInvalidDB(&err)

	st := r.loadState()
	if st == nil {
		return Value{}, false, 0, ErrClosed
	}
	addr, err := parseIPAddress(ipAddress)
	if err != nil {
		return Value{}, false, 0, err
	}
	return st.lookupAddr(addr)
}

// GetAddrWithPrefixLen looks up a parsed [netip.Addr] and returns the decoded
// [Value], whether a record was found, and the matched network prefix length
// (PHP: MaxMind\Db\Reader::getWithPrefixLen).
func (r *Reader) GetAddrWithPrefixLen(addr netip.Addr) (val Value, found bool, prefixLen int, err error) {
	defer recoverAsInvalidDB(&err)

	st := r.loadState()
	if st == nil {
		return Value{}, false, 0, ErrClosed
	}
	return st.lookupAddr(addr)
}

// Lookup looks up ipAddress and decodes any matching record directly into dst
// (see [Value.Decode]). Returns whether a record was found.
func (r *Reader) Lookup(ipAddress string, dst any) (bool, error) {
	val, found, err := r.Get(ipAddress)
	if err != nil || !found {
		return found, err
	}
	if err := val.Decode(dst); err != nil {
		return true, err
	}
	return true, nil
}

// LookupAddr looks up addr and decodes any matching record directly into dst
// (see [Value.Decode]). Returns whether a record was found.
func (r *Reader) LookupAddr(addr netip.Addr, dst any) (bool, error) {
	val, found, err := r.GetAddr(addr)
	if err != nil || !found {
		return found, err
	}
	if err := val.Decode(dst); err != nil {
		return true, err
	}
	return true, nil
}

func (st *readerState) lookupAddr(addr netip.Addr) (Value, bool, int, error) {
	record, prefixLen, err := st.findAddress(addr)
	if err != nil {
		return Value{}, false, 0, err
	}
	if record == st.meta.NodeCount {
		return Value{}, false, prefixLen, nil
	}

	nodeCount := uint64(st.meta.NodeCount)
	rec64 := uint64(record)
	if rec64 < nodeCount+dataSectionSeparator {
		return Value{}, false, 0, invalidDB("search tree record %d points inside data section separator", record)
	}

	dataOffset := rec64 - nodeCount - dataSectionSeparator
	if dataOffset >= uint64(len(st.dataSection)) || dataOffset > uint64(math.MaxInt) {
		return Value{}, false, 0, invalidDB("search tree data offset %d out of bounds (data section length %d)", dataOffset, len(st.dataSection))
	}

	dec := newDecoder(st.dataSection, st.cfg, false)
	val, err := dec.decodeRoot(int(dataOffset))
	if err != nil {
		return Value{}, false, 0, err
	}
	return val, true, prefixLen, nil
}

func (r *Reader) loadState() *readerState {
	if r == nil {
		return nil
	}
	return r.state.Load()
}

func recoverAsInvalidDB(errp *error) {
	if rec := recover(); rec != nil {
		*errp = invalidDB("recovered internal panic: %v", rec)
	}
}
