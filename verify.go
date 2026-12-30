package mmdb

// Verify checks the separator, tree depth and every distinct reachable record.
// Use it before installing a database, for example if err := reader.Verify(); err != nil { return err }.
// This is an extra check beyond PHP's MaxMind DB reader constructor.
func (r *Reader) Verify() error {
	st := r.loadState()
	if st == nil {
		return ErrClosed
	}
	for _, b := range st.data[len(st.searchTree) : len(st.searchTree)+dataSectionSeparator] {
		if b != 0 {
			return invalidDB("invalid data separator")
		}
	}
	limit := 128
	if st.meta.IPVersion == 4 {
		limit = 32
	}
	// Shared subtrees may occur at different depths. Cache their height, not just a visited bit.
	heights := make([]byte, st.meta.NodeCount)
	seen := make([]byte, (len(st.dataSection)+7)/8)
	var walk func(uint32, int) (int, error)
	walk = func(node uint32, remaining int) (int, error) {
		if node == st.meta.NodeCount {
			return 0, nil
		}
		if node > st.meta.NodeCount {
			offset := int64(node) - int64(st.meta.NodeCount) - dataSectionSeparator
			if offset < 0 || offset >= int64(len(st.dataSection)) {
				return 0, invalidDB("invalid data offset")
			}
			mask := byte(1 << (offset % 8))
			if seen[offset/8]&mask == 0 {
				dec := newDecoder(st.dataSection, st.cfg, false)
				if _, err := dec.decodeRoot(int(offset)); err != nil {
					return 0, err
				}
				seen[offset/8] |= mask
			}
			return 0, nil
		}
		if remaining == 0 || int(heights[node]) > remaining {
			return 0, invalidDB("invalid tree depth")
		}
		if heights[node] != 0 {
			return int(heights[node]), nil
		}
		height := 0
		for bit := byte(0); bit < 2; bit++ {
			child, err := readNodeRecord(st.searchTree, st.meta.NodeByteSize, st.meta.RecordSize, node, bit)
			if err != nil {
				return 0, err
			}
			h, err := walk(child, remaining-1)
			if err != nil {
				return 0, err
			}
			height = max(height, h+1)
		}
		heights[node] = byte(height)
		return height, nil
	}
	_, err := walk(0, limit)
	return err
}
