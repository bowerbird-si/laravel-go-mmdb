package mmdb

import (
	"encoding/binary"
	"fmt"
	"net/netip"
)

func parseIPAddress(ip string) (netip.Addr, error) {
	if ip == "" {
		return netip.Addr{}, fmt.Errorf("%w: empty IP address", ErrInvalidIP)
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("%w: %q", ErrInvalidIP, ip)
	}
	if addr.Zone() != "" {
		return netip.Addr{}, fmt.Errorf("%w: IPv6 zone identifier is not allowed in %q", ErrInvalidIP, ip)
	}
	return addr, nil
}

func validateAddr(addr netip.Addr) error {
	if !addr.IsValid() {
		return fmt.Errorf("%w: invalid netip.Addr", ErrInvalidIP)
	}
	if addr.Zone() != "" {
		return fmt.Errorf("%w: IPv6 zone identifier is not allowed", ErrInvalidIP)
	}
	return nil
}

func computeIPv4Start(searchTree []byte, meta Metadata) (uint32, error) {
	if meta.IPVersion != 6 {
		return 0, nil
	}
	node := uint32(0)
	for i := 0; i < 96 && node < meta.NodeCount; i++ {
		next, err := readNodeRecord(searchTree, meta.NodeByteSize, meta.RecordSize, node, 0)
		if err != nil {
			return 0, err
		}
		node = next
	}
	return node, nil
}

// Recheck bounds here even for nodes validated by the tree walk.
func readNodeRecord(searchTree []byte, nodeByteSize uint32, recordSize uint16, node uint32, bit byte) (uint32, error) {
	offset := uint64(node) * uint64(nodeByteSize)
	width := uint64(nodeByteSize)
	if offset > uint64(len(searchTree)) || width > uint64(len(searchTree))-offset {
		return 0, invalidDB("search tree node %d out of bounds", node)
	}
	b := searchTree[int(offset):int(offset+width)]

	switch recordSize {
	case 24:
		if bit == 0 {
			return uint32(b[0])<<16 | uint32(b[1])<<8 | uint32(b[2]), nil
		}
		return uint32(b[3])<<16 | uint32(b[4])<<8 | uint32(b[5]), nil
	case 28:
		if bit == 0 {
			return uint32(b[3]&0xF0)<<20 | uint32(b[0])<<16 | uint32(b[1])<<8 | uint32(b[2]), nil
		}
		return uint32(b[3]&0x0F)<<24 | uint32(b[4])<<16 | uint32(b[5])<<8 | uint32(b[6]), nil
	case 32:
		if bit == 0 {
			return binary.BigEndian.Uint32(b[0:4]), nil
		}
		return binary.BigEndian.Uint32(b[4:8]), nil
	default:
		return 0, invalidDB("unsupported record size %d", recordSize)
	}
}

func (st *readerState) findAddress(addr netip.Addr) (record uint32, prefixLen int, err error) {
	if err := validateAddr(addr); err != nil {
		return 0, 0, err
	}

	var (
		raw       [16]byte
		bitCount  int
		startNode uint32
	)
	if addr.Is4() {
		v4 := addr.As4()
		copy(raw[:4], v4[:])
		bitCount = 32
		if st.meta.IPVersion == 6 {
			startNode = st.ipv4Start
		}
	} else {
		if st.meta.IPVersion == 4 {
			return 0, 0, fmt.Errorf("%w: %s", ErrIPv6InIPv4Database, addr.String())
		}
		raw = addr.As16()
		bitCount = 128
		startNode = 0
	}

	node := startNode
	if node < st.meta.NodeCount {
		for i := range bitCount {
			bit := (raw[i>>3] >> uint(7-(i&7))) & 1
			next, err := readNodeRecord(st.searchTree, st.meta.NodeByteSize, st.meta.RecordSize, node, bit)
			if err != nil {
				return 0, 0, err
			}
			node = next
			prefixLen = i + 1
			if node >= st.meta.NodeCount {
				break
			}
		}
	}

	if node < st.meta.NodeCount {
		return 0, 0, invalidDB("search tree reached maximum depth (%d bits) without finding a leaf node", bitCount)
	}
	return node, prefixLen, nil
}
