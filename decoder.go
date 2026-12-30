package mmdb

import (
	"bytes"
	"encoding/binary"
	"math"
	"unicode/utf8"
)

const (
	typeExtended  = 0
	typePointer   = 1
	typeUTF8Str   = 2
	typeDouble    = 3
	typeBytes     = 4
	typeUint16    = 5
	typeUint32    = 6
	typeMap       = 7
	typeInt32     = 8
	typeUint64    = 9
	typeUint128   = 10
	typeArray     = 11
	typeContainer = 12 // deprecated
	typeEndMarker = 13 // deprecated
	typeBoolean   = 14
	typeFloat     = 15

	// Bound speculative allocation independently of the value budget.
	maxInitialContainerCap = 1024
)

type decoder struct {
	buf                 []byte
	maxDepth            int
	maxValues           int
	maxPayloadBytes     int
	remainingValues     int
	remainingPayload    int
	rejectDuplicateKeys bool
}

func newDecoder(buf []byte, cfg Config, rejectDuplicateKeys bool) decoder {
	return decoder{
		buf:                 buf,
		maxDepth:            cfg.MaxDepth,
		maxValues:           cfg.MaxValues,
		maxPayloadBytes:     cfg.MaxPayloadBytes,
		remainingValues:     cfg.MaxValues,
		remainingPayload:    cfg.MaxPayloadBytes,
		rejectDuplicateKeys: rejectDuplicateKeys,
	}
}

func (d *decoder) decodeRoot(offset int) (Value, error) {
	if offset < 0 || offset >= len(d.buf) {
		return Value{}, invalidDB("data offset %d out of bounds (section length %d)", offset, len(d.buf))
	}
	if d.remainingValues < 1 {
		return Value{}, decoderLimitError(LimitValues, d.maxValues, "root value exceeds limit")
	}
	d.remainingValues--
	var stack []decodeFrame
decode:
	for {
		before := len(stack)
		value, next, err := d.readValue(offset, &stack)
		if err != nil {
			return Value{}, err
		}
		offset = next
		if len(stack) > before {
			continue
		}
		for len(stack) > 0 {
			top := &stack[len(stack)-1]
			switch top.kind {
			case typePointer:
				offset = top.resume
			case typeArray:
				top.array = append(top.array, value)
				top.left--
				if top.left > 0 {
					continue decode
				}
				value = ArrayValue(top.array)
			case typeMap:
				if !top.haveKey {
					key, ok := value.AsString()
					if !ok {
						return Value{}, invalidDB("map key must be utf8_string, got %s", value.Kind())
					}
					if _, exists := top.entries[key]; exists && d.rejectDuplicateKeys {
						return Value{}, invalidDB("duplicate metadata map key %q", key)
					}
					top.key, top.haveKey = key, true
					continue decode
				}
				top.entries[top.key] = value
				top.haveKey = false
				top.left--
				if top.left > 0 {
					continue decode
				}
				value = MapValue(top.entries)
			}
			*top = decodeFrame{}
			stack = stack[:len(stack)-1]
		}
		return value, nil
	}
}

// A frame holds a partially decoded container or the position after a pointer.
type decodeFrame struct {
	kind         int
	resume, left int
	array        []Value
	entries      map[string]Value
	key          string
	haveKey      bool
}

// readValue returns a complete value or pushes a frame and returns its first child offset.
func (d *decoder) readValue(offset int, stack *[]decodeFrame) (Value, int, error) {
	depth := len(*stack)
	if offset < 0 || offset >= len(d.buf) {
		return Value{}, 0, invalidDB("unexpected end of data section at offset %d", offset)
	}

	ctrl := d.buf[offset]
	offset++

	typeNum := int(ctrl >> 5)
	if typeNum == typePointer {
		if depth > 0 && (*stack)[depth-1].kind == typePointer {
			return Value{}, 0, invalidDB("pointer to another pointer")
		}
		if depth >= d.maxDepth {
			return Value{}, 0, decoderLimitError(LimitDepth, d.maxDepth, "pointer depth exceeded")
		}
		ptrOffset, nextOffset, err := d.decodePointer(ctrl, offset)
		if err != nil {
			return Value{}, 0, err
		}
		if ptrOffset >= uint64(len(d.buf)) {
			return Value{}, 0, invalidDB("pointer target %d out of bounds (section length %d)", ptrOffset, len(d.buf))
		}
		*stack = append(*stack, decodeFrame{kind: typePointer, resume: nextOffset})
		return Value{}, int(ptrOffset), nil
	}

	if typeNum == typeExtended {
		if offset >= len(d.buf) {
			return Value{}, 0, invalidDB("truncated extended type byte")
		}
		ext := d.buf[offset]
		offset++
		if ext == 0 {
			return Value{}, 0, invalidDB("extended type byte 0 resolves below 8")
		}
		typeNum = int(ext) + 7
	}

	switch typeNum {
	case typeUTF8Str, typeDouble, typeBytes, typeUint16, typeUint32, typeMap,
		typeInt32, typeUint64, typeUint128, typeArray, typeBoolean, typeFloat:
	case typeContainer, typeEndMarker:
		return Value{}, 0, invalidDB("deprecated data type %d", typeNum)
	default:
		return Value{}, 0, invalidDB("unknown data type %d", typeNum)
	}

	sizeBits := int(ctrl & 0x1F)
	if typeNum == typeBoolean {
		if sizeBits > 1 {
			return Value{}, 0, invalidDB("invalid boolean size %d", sizeBits)
		}
		return BoolValue(sizeBits == 1), offset, nil
	}

	size, offset, err := d.decodeSize(sizeBits, offset)
	if err != nil {
		return Value{}, 0, err
	}

	switch typeNum {
	case typeUTF8Str:
		if size > d.remainingPayload {
			return Value{}, 0, decoderLimitError(LimitPayloadBytes, d.maxPayloadBytes, "utf8 string exceeds payload limit")
		}
		d.remainingPayload -= size
		raw, next, err := d.readSlice(offset, size)
		if err != nil {
			return Value{}, 0, err
		}
		if !utf8.Valid(raw) {
			return Value{}, 0, invalidDB("invalid UTF-8 string")
		}
		return StringValue(string(raw)), next, nil

	case typeBytes:
		if size > d.remainingPayload {
			return Value{}, 0, decoderLimitError(LimitPayloadBytes, d.maxPayloadBytes, "bytes field exceeds payload limit")
		}
		d.remainingPayload -= size
		raw, next, err := d.readSlice(offset, size)
		if err != nil {
			return Value{}, 0, err
		}
		if size == 0 {
			return Value{kind: KindBytes, bytes: []byte{}}, next, nil
		}
		return Value{kind: KindBytes, bytes: bytes.Clone(raw)}, next, nil

	case typeDouble:
		if size != 8 {
			return Value{}, 0, invalidDB("double size %d must be 8", size)
		}
		raw, next, err := d.readSlice(offset, 8)
		if err != nil {
			return Value{}, 0, err
		}
		return DoubleValue(math.Float64frombits(binary.BigEndian.Uint64(raw))), next, nil

	case typeFloat:
		if size != 4 {
			return Value{}, 0, invalidDB("float size %d must be 4", size)
		}
		raw, next, err := d.readSlice(offset, 4)
		if err != nil {
			return Value{}, 0, err
		}
		return FloatValue(math.Float32frombits(binary.BigEndian.Uint32(raw))), next, nil

	case typeUint16:
		if size > 2 {
			return Value{}, 0, invalidDB("uint16 size %d exceeds 2", size)
		}
		raw, next, err := d.readSlice(offset, size)
		if err != nil {
			return Value{}, 0, err
		}
		var v uint16
		for _, b := range raw {
			v = (v << 8) | uint16(b)
		}
		return Uint16Value(v), next, nil

	case typeUint32:
		if size > 4 {
			return Value{}, 0, invalidDB("uint32 size %d exceeds 4", size)
		}
		raw, next, err := d.readSlice(offset, size)
		if err != nil {
			return Value{}, 0, err
		}
		var v uint32
		for _, b := range raw {
			v = (v << 8) | uint32(b)
		}
		return Uint32Value(v), next, nil

	case typeInt32:
		if size > 4 {
			return Value{}, 0, invalidDB("int32 size %d exceeds 4", size)
		}
		raw, next, err := d.readSlice(offset, size)
		if err != nil {
			return Value{}, 0, err
		}
		var v uint32
		for _, b := range raw {
			v = (v << 8) | uint32(b)
		}
		return Int32Value(int32(v)), next, nil

	case typeUint64:
		if size > 8 {
			return Value{}, 0, invalidDB("uint64 size %d exceeds 8", size)
		}
		raw, next, err := d.readSlice(offset, size)
		if err != nil {
			return Value{}, 0, err
		}
		var v uint64
		for _, b := range raw {
			v = (v << 8) | uint64(b)
		}
		return Uint64Value(v), next, nil

	case typeUint128:
		// Check width before reading, even though Uint128FromBytes also checks it.
		if size > 16 {
			return Value{}, 0, invalidDB("uint128 size %d exceeds 16", size)
		}
		raw, next, err := d.readSlice(offset, size)
		if err != nil {
			return Value{}, 0, err
		}
		u, err := Uint128FromBytes(raw)
		if err != nil {
			return Value{}, 0, err
		}
		return Uint128Value(u), next, nil

	case typeArray:
		if depth >= d.maxDepth {
			return Value{}, 0, decoderLimitError(LimitDepth, d.maxDepth, "array depth exceeded")
		}
		if size > d.remainingValues {
			return Value{}, 0, decoderLimitError(LimitValues, d.maxValues, "array exceeds value count limit")
		}
		d.remainingValues -= size
		capHint := min(size, maxInitialContainerCap)
		arr := make([]Value, 0, capHint)
		if size == 0 {
			return ArrayValue(arr), offset, nil
		}
		*stack = append(*stack, decodeFrame{kind: typeArray, left: size, array: arr})
		return Value{}, offset, nil

	case typeMap:
		if depth >= d.maxDepth {
			return Value{}, 0, decoderLimitError(LimitDepth, d.maxDepth, "map depth exceeded")
		}
		if size > d.remainingValues/2 {
			return Value{}, 0, decoderLimitError(LimitValues, d.maxValues, "map exceeds value count limit")
		}
		d.remainingValues -= 2 * size
		capHint := min(size, maxInitialContainerCap)
		m := make(map[string]Value, capHint)
		if size == 0 {
			return MapValue(m), offset, nil
		}
		*stack = append(*stack, decodeFrame{kind: typeMap, left: size, entries: m})
		return Value{}, offset, nil

	default:
		return Value{}, 0, invalidDB("unknown data type %d", typeNum)
	}
}

func (d *decoder) decodePointer(ctrl byte, offset int) (uint64, int, error) {
	sizeBits := (ctrl >> 3) & 0x03
	valBits := uint64(ctrl & 0x07)

	switch sizeBits {
	case 0:
		raw, next, err := d.readSlice(offset, 1)
		if err != nil {
			return 0, 0, err
		}
		return (valBits << 8) | uint64(raw[0]), next, nil
	case 1:
		raw, next, err := d.readSlice(offset, 2)
		if err != nil {
			return 0, 0, err
		}
		return ((valBits << 16) | uint64(binary.BigEndian.Uint16(raw))) + 2048, next, nil
	case 2:
		raw, next, err := d.readSlice(offset, 3)
		if err != nil {
			return 0, 0, err
		}
		u24 := (uint64(raw[0]) << 16) | (uint64(raw[1]) << 8) | uint64(raw[2])
		return ((valBits << 24) | u24) + 526336, next, nil
	default: // 3
		raw, next, err := d.readSlice(offset, 4)
		if err != nil {
			return 0, 0, err
		}
		return uint64(binary.BigEndian.Uint32(raw)), next, nil
	}
}

func (d *decoder) decodeSize(sizeBits int, offset int) (int, int, error) {
	switch sizeBits {
	case 29:
		raw, next, err := d.readSlice(offset, 1)
		if err != nil {
			return 0, 0, err
		}
		return 29 + int(raw[0]), next, nil
	case 30:
		raw, next, err := d.readSlice(offset, 2)
		if err != nil {
			return 0, 0, err
		}
		return 285 + int(binary.BigEndian.Uint16(raw)), next, nil
	case 31:
		raw, next, err := d.readSlice(offset, 3)
		if err != nil {
			return 0, 0, err
		}
		u24 := (int(raw[0]) << 16) | (int(raw[1]) << 8) | int(raw[2])
		return 65821 + u24, next, nil
	default:
		return sizeBits, offset, nil
	}
}

// Keep negative bounds checks here even though wire sizes are unsigned.
func (d *decoder) readSlice(offset int, length int) ([]byte, int, error) {
	if offset < 0 || length < 0 || offset > len(d.buf) || length > len(d.buf)-offset {
		return nil, 0, invalidDB("truncated data section (offset=%d, length=%d, section=%d)", offset, length, len(d.buf))
	}
	return d.buf[offset : offset+length], offset + length, nil
}
