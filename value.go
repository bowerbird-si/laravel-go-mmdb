package mmdb

import (
	"bytes"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"strconv"
	"strings"
)

// Kind identifies the MaxMind DB data type held by a [Value].
type Kind uint8

const (
	// KindInvalid represents the zero [Value] (no decoded data).
	KindInvalid Kind = iota
	// KindUTF8String is a UTF-8 string (MMDB type 2).
	KindUTF8String
	// KindDouble is an IEEE-754 binary64 floating-point number (MMDB type 3).
	KindDouble
	// KindFloat is an IEEE-754 binary32 floating-point number (MMDB extended type 15).
	KindFloat
	// KindBytes is an arbitrary byte slice (MMDB type 4).
	KindBytes
	// KindUint16 is an unsigned 16-bit integer (MMDB type 5).
	KindUint16
	// KindUint32 is an unsigned 32-bit integer (MMDB type 6).
	KindUint32
	// KindInt32 is a signed 32-bit integer (MMDB extended type 8).
	KindInt32
	// KindUint64 is an unsigned 64-bit integer (MMDB extended type 9).
	KindUint64
	// KindUint128 is an unsigned 128-bit integer (MMDB extended type 10).
	KindUint128
	// KindBool is a boolean value (MMDB extended type 14).
	KindBool
	// KindArray is an ordered slice of [Value] elements (MMDB extended type 11).
	KindArray
	// KindMap is a key-value map with UTF-8 string keys (MMDB type 7).
	KindMap
)

// String returns the human-readable MaxMind DB type name for k.
func (k Kind) String() string {
	switch k {
	case KindUTF8String:
		return "utf8_string"
	case KindDouble:
		return "double"
	case KindFloat:
		return "float"
	case KindBytes:
		return "bytes"
	case KindUint16:
		return "uint16"
	case KindUint32:
		return "uint32"
	case KindInt32:
		return "int32"
	case KindUint64:
		return "uint64"
	case KindUint128:
		return "uint128"
	case KindBool:
		return "boolean"
	case KindArray:
		return "array"
	case KindMap:
		return "map"
	default:
		return "invalid"
	}
}

// Value holds a single typed value decoded from a MaxMind DB data section.
// Use [Value.Kind] and the typed As* accessors, [Value.Get], [Value.Path],
// [Value.Any], or [Value.Decode] to inspect it.
type Value struct {
	kind  Kind
	str   string
	num   uint64
	u128  Uint128
	bytes []byte
	arr   []Value
	obj   map[string]Value
}

// StringValue constructs a [KindUTF8String] value.
func StringValue(s string) Value { return Value{kind: KindUTF8String, str: s} }

// DoubleValue constructs a [KindDouble] value.
func DoubleValue(f float64) Value { return Value{kind: KindDouble, num: math.Float64bits(f)} }

// FloatValue constructs a [KindFloat] value.
func FloatValue(f float32) Value { return Value{kind: KindFloat, num: uint64(math.Float32bits(f))} }

// BytesValue constructs a [KindBytes] value holding a copy of b.
func BytesValue(b []byte) Value {
	cp := make([]byte, len(b))
	copy(cp, b)
	return Value{kind: KindBytes, bytes: cp}
}

// Uint16Value constructs a [KindUint16] value.
func Uint16Value(v uint16) Value { return Value{kind: KindUint16, num: uint64(v)} }

// Uint32Value constructs a [KindUint32] value.
func Uint32Value(v uint32) Value { return Value{kind: KindUint32, num: uint64(v)} }

// Int32Value constructs a [KindInt32] value.
func Int32Value(v int32) Value { return Value{kind: KindInt32, num: uint64(uint32(v))} }

// Uint64Value constructs a [KindUint64] value.
func Uint64Value(v uint64) Value { return Value{kind: KindUint64, num: v} }

// Uint128Value constructs a [KindUint128] value.
func Uint128Value(v Uint128) Value { return Value{kind: KindUint128, u128: v} }

// BoolValue constructs a [KindBool] value.
func BoolValue(v bool) Value {
	var n uint64
	if v {
		n = 1
	}
	return Value{kind: KindBool, num: n}
}

// ArrayValue constructs a [KindArray] value.
func ArrayValue(elems []Value) Value {
	if elems == nil {
		elems = []Value{}
	}
	return Value{kind: KindArray, arr: elems}
}

// MapValue constructs a [KindMap] value.
func MapValue(entries map[string]Value) Value {
	if entries == nil {
		entries = map[string]Value{}
	}
	return Value{kind: KindMap, obj: entries}
}

// Kind returns the MaxMind DB type of v.
func (v Value) Kind() Kind { return v.kind }

// IsValid reports whether v holds a decoded value (Kind() != KindInvalid).
func (v Value) IsValid() bool { return v.kind != KindInvalid }

// AsString returns the UTF-8 string if v has [KindUTF8String].
func (v Value) AsString() (string, bool) {
	if v.kind != KindUTF8String {
		return "", false
	}
	return v.str, true
}

// AsFloat64 returns the IEEE-754 binary64 value if v has [KindDouble].
func (v Value) AsFloat64() (float64, bool) {
	if v.kind != KindDouble {
		return 0, false
	}
	return math.Float64frombits(v.num), true
}

// AsFloat32 returns the IEEE-754 binary32 value if v has [KindFloat].
func (v Value) AsFloat32() (float32, bool) {
	if v.kind != KindFloat {
		return 0, false
	}
	return math.Float32frombits(uint32(v.num)), true
}

// AsBytes returns a copy of the raw byte slice if v has [KindBytes].
func (v Value) AsBytes() ([]byte, bool) {
	if v.kind != KindBytes {
		return nil, false
	}
	if len(v.bytes) == 0 {
		return []byte{}, true
	}
	return bytes.Clone(v.bytes), true
}

// AsUint16 returns the uint16 value if v has [KindUint16].
func (v Value) AsUint16() (uint16, bool) {
	if v.kind != KindUint16 {
		return 0, false
	}
	return uint16(v.num), true
}

// AsUint32 returns the uint32 value if v has [KindUint32].
func (v Value) AsUint32() (uint32, bool) {
	if v.kind != KindUint32 {
		return 0, false
	}
	return uint32(v.num), true
}

// AsInt32 returns the int32 value if v has [KindInt32].
func (v Value) AsInt32() (int32, bool) {
	if v.kind != KindInt32 {
		return 0, false
	}
	return int32(uint32(v.num)), true
}

// AsUint64 returns the uint64 value if v has [KindUint64].
func (v Value) AsUint64() (uint64, bool) {
	if v.kind != KindUint64 {
		return 0, false
	}
	return v.num, true
}

// AsUint128 returns the [Uint128] value if v has [KindUint128].
func (v Value) AsUint128() (Uint128, bool) {
	if v.kind != KindUint128 {
		return Uint128{}, false
	}
	return v.u128, true
}

// AsBool returns the boolean value if v has [KindBool].
func (v Value) AsBool() (bool, bool) {
	if v.kind != KindBool {
		return false, false
	}
	return v.num != 0, true
}

// AsArray returns the element slice if v has [KindArray].
func (v Value) AsArray() ([]Value, bool) {
	if v.kind != KindArray {
		return nil, false
	}
	return v.arr, true
}

// AsMap returns the map entries if v has [KindMap].
func (v Value) AsMap() (map[string]Value, bool) {
	if v.kind != KindMap {
		return nil, false
	}
	return v.obj, true
}

// Get looks up key when v has [KindMap].
func (v Value) Get(key string) (Value, bool) {
	if v.kind != KindMap {
		return Value{}, false
	}
	val, ok := v.obj[key]
	return val, ok
}

// Path traverses nested maps along keys, returning the final [Value] if every
// key exists and every intermediate value has [KindMap].
func (v Value) Path(keys ...string) (Value, bool) {
	cur := v
	for _, key := range keys {
		next, ok := cur.Get(key)
		if !ok {
			return Value{}, false
		}
		cur = next
	}
	return cur, cur.IsValid()
}

// Any recursively converts v into plain Go values: string, float64, float32,
// []byte, uint16, uint32, int32, uint64, [Uint128], bool, []any, or
// map[string]any. An invalid [Value] converts to nil.
func (v Value) Any() any {
	switch v.kind {
	case KindUTF8String:
		return v.str
	case KindDouble:
		return math.Float64frombits(v.num)
	case KindFloat:
		return math.Float32frombits(uint32(v.num))
	case KindBytes:
		if len(v.bytes) == 0 {
			return []byte{}
		}
		return bytes.Clone(v.bytes)
	case KindUint16:
		return uint16(v.num)
	case KindUint32:
		return uint32(v.num)
	case KindInt32:
		return int32(uint32(v.num))
	case KindUint64:
		return v.num
	case KindUint128:
		return v.u128
	case KindBool:
		return v.num != 0
	case KindArray:
		out := make([]any, len(v.arr))
		for i, elem := range v.arr {
			out[i] = elem.Any()
		}
		return out
	case KindMap:
		out := make(map[string]any, len(v.obj))
		for k, val := range v.obj {
			out[k] = val.Any()
		}
		return out
	default:
		return nil
	}
}

var (
	valueType   = reflect.TypeFor[Value]()
	uint128Type = reflect.TypeFor[Uint128]()
	bigIntType  = reflect.TypeFor[big.Int]()
	byteSliceT  = reflect.TypeFor[[]byte]()
)

// Decode populates dst from v. dst must be a non-nil pointer. Struct fields
// match map keys using the `mmdb:"name"` tag first, falling back to the
// `maxminddb:"name"` tag, the `json:"name"` tag, or the Go field name. Tag
// value `"-"` ignores a field.
func (v Value) Decode(dst any) error {
	if dst == nil {
		return fmt.Errorf("%w: decode destination must be a non-nil pointer", ErrInvalidOption)
	}
	rv := reflect.ValueOf(dst)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("%w: decode destination must be a non-nil pointer", ErrInvalidOption)
	}
	return decodeValueInto(v, rv.Elem())
}

func decodeValueInto(v Value, target reflect.Value) error {
	if !v.IsValid() {
		target.SetZero()
		return nil
	}

	if target.Type() == valueType {
		target.Set(reflect.ValueOf(v))
		return nil
	}

	if target.Kind() == reflect.Interface {
		if target.NumMethod() != 0 {
			return fmt.Errorf("mmdb: cannot decode %s into non-empty interface %s", v.Kind(), target.Type())
		}
		target.Set(reflect.ValueOf(v.Any()))
		return nil
	}

	for target.Kind() == reflect.Pointer {
		if target.Type().Elem() == bigIntType {
			bi, err := valueToBigInt(v)
			if err != nil {
				return err
			}
			target.Set(reflect.ValueOf(bi))
			return nil
		}
		if target.IsNil() {
			target.Set(reflect.New(target.Type().Elem()))
		}
		target = target.Elem()
	}

	if target.Type() == valueType {
		target.Set(reflect.ValueOf(v))
		return nil
	}
	if target.Type() == uint128Type {
		u, err := valueToUint128(v)
		if err != nil {
			return err
		}
		target.Set(reflect.ValueOf(u))
		return nil
	}
	if target.Type() == bigIntType {
		bi, err := valueToBigInt(v)
		if err != nil {
			return err
		}
		target.Set(reflect.ValueOf(*bi))
		return nil
	}

	switch target.Kind() {
	case reflect.String:
		s, ok := v.AsString()
		if !ok {
			return fmt.Errorf("mmdb: cannot decode %s into string", v.Kind())
		}
		target.SetString(s)
		return nil

	case reflect.Bool:
		b, ok := v.AsBool()
		if !ok {
			return fmt.Errorf("mmdb: cannot decode %s into bool", v.Kind())
		}
		target.SetBool(b)
		return nil

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := valueToInt64(v)
		if err != nil {
			return err
		}
		if target.OverflowInt(n) {
			return fmt.Errorf("mmdb: value %d overflows %s", n, target.Type())
		}
		target.SetInt(n)
		return nil

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		n, err := valueToUint64(v)
		if err != nil {
			return err
		}
		if target.OverflowUint(n) {
			return fmt.Errorf("mmdb: value %d overflows %s", n, target.Type())
		}
		target.SetUint(n)
		return nil

	case reflect.Float32, reflect.Float64:
		f, err := valueToFloat64(v)
		if err != nil {
			return err
		}
		if target.Kind() == reflect.Float32 && !math.IsNaN(f) && !math.IsInf(f, 0) && math.Abs(f) > math.MaxFloat32 {
			return fmt.Errorf("mmdb: value %g overflows float32", f)
		}
		target.SetFloat(f)
		return nil

	case reflect.Slice:
		if target.Type() == byteSliceT {
			b, ok := v.AsBytes()
			if !ok {
				return fmt.Errorf("mmdb: cannot decode %s into []byte", v.Kind())
			}
			target.SetBytes(b)
			return nil
		}
		arr, ok := v.AsArray()
		if !ok {
			return fmt.Errorf("mmdb: cannot decode %s into %s", v.Kind(), target.Type())
		}
		out := reflect.MakeSlice(target.Type(), len(arr), len(arr))
		for i, elem := range arr {
			if err := decodeValueInto(elem, out.Index(i)); err != nil {
				return fmt.Errorf("mmdb: index %d: %w", i, err)
			}
		}
		target.Set(out)
		return nil

	case reflect.Map:
		m, ok := v.AsMap()
		if !ok {
			return fmt.Errorf("mmdb: cannot decode %s into %s", v.Kind(), target.Type())
		}
		if target.Type().Key().Kind() != reflect.String {
			return fmt.Errorf("mmdb: map destination key type must be string, got %s", target.Type().Key())
		}
		out := reflect.MakeMapWithSize(target.Type(), len(m))
		for k, val := range m {
			elem := reflect.New(target.Type().Elem()).Elem()
			if err := decodeValueInto(val, elem); err != nil {
				return fmt.Errorf("mmdb: key %q: %w", k, err)
			}
			keyVal := reflect.ValueOf(k).Convert(target.Type().Key())
			out.SetMapIndex(keyVal, elem)
		}
		target.Set(out)
		return nil

	case reflect.Struct:
		m, ok := v.AsMap()
		if !ok {
			return fmt.Errorf("mmdb: cannot decode %s into struct %s", v.Kind(), target.Type())
		}
		return decodeMapIntoStruct(m, target)

	default:
		return fmt.Errorf("mmdb: unsupported decode destination type %s", target.Type())
	}
}

func decodeMapIntoStruct(m map[string]Value, target reflect.Value) error {
	t := target.Type()
	for i := range t.NumField() {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		if sf.Anonymous && sf.Type.Kind() == reflect.Struct {
			if err := decodeMapIntoStruct(m, target.Field(i)); err != nil {
				return err
			}
			continue
		}
		name, skip := structFieldKey(sf)
		if skip {
			continue
		}
		val, exists := m[name]
		if !exists {
			continue
		}
		if err := decodeValueInto(val, target.Field(i)); err != nil {
			return fmt.Errorf("mmdb: field %s: %w", sf.Name, err)
		}
	}
	return nil
}

func structFieldKey(sf reflect.StructField) (string, bool) {
	for _, tagKey := range []string{"mmdb", "maxminddb", "json"} {
		tag, ok := sf.Tag.Lookup(tagKey)
		if !ok {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if name == "-" {
			return "", true
		}
		if name != "" {
			return name, false
		}
	}
	return sf.Name, false
}

func valueToUint64(v Value) (uint64, error) {
	switch v.kind {
	case KindUint16:
		return v.num, nil
	case KindUint32:
		return v.num, nil
	case KindUint64:
		return v.num, nil
	case KindInt32:
		n := int32(uint32(v.num))
		if n < 0 {
			return 0, fmt.Errorf("mmdb: negative int32 %d overflows unsigned integer", n)
		}
		return uint64(n), nil
	case KindUint128:
		if v.u128.hi != 0 {
			return 0, fmt.Errorf("mmdb: uint128 %s overflows uint64", v.u128.String())
		}
		return v.u128.lo, nil
	default:
		return 0, fmt.Errorf("mmdb: cannot decode %s into unsigned integer", v.Kind())
	}
}

func valueToInt64(v Value) (int64, error) {
	switch v.kind {
	case KindInt32:
		return int64(int32(uint32(v.num))), nil
	case KindUint16:
		return int64(v.num), nil
	case KindUint32:
		return int64(v.num), nil
	case KindUint64:
		if v.num > math.MaxInt64 {
			return 0, fmt.Errorf("mmdb: uint64 %s overflows int64", strconv.FormatUint(v.num, 10))
		}
		return int64(v.num), nil
	case KindUint128:
		if v.u128.hi != 0 || v.u128.lo > math.MaxInt64 {
			return 0, fmt.Errorf("mmdb: uint128 %s overflows int64", v.u128.String())
		}
		return int64(v.u128.lo), nil
	default:
		return 0, fmt.Errorf("mmdb: cannot decode %s into signed integer", v.Kind())
	}
}

func valueToUint128(v Value) (Uint128, error) {
	switch v.kind {
	case KindUint128:
		return v.u128, nil
	case KindUint16, KindUint32, KindUint64:
		return Uint128{lo: v.num}, nil
	case KindInt32:
		n := int32(uint32(v.num))
		if n < 0 {
			return Uint128{}, fmt.Errorf("mmdb: negative int32 %d overflows Uint128", n)
		}
		return Uint128{lo: uint64(n)}, nil
	default:
		return Uint128{}, fmt.Errorf("mmdb: cannot decode %s into Uint128", v.Kind())
	}
}

func valueToBigInt(v Value) (*big.Int, error) {
	switch v.kind {
	case KindUint128:
		return v.u128.BigInt(), nil
	case KindUint16, KindUint32, KindUint64:
		return new(big.Int).SetUint64(v.num), nil
	case KindInt32:
		return big.NewInt(int64(int32(uint32(v.num)))), nil
	default:
		return nil, fmt.Errorf("mmdb: cannot decode %s into big.Int", v.Kind())
	}
}

func valueToFloat64(v Value) (float64, error) {
	switch v.kind {
	case KindDouble:
		return math.Float64frombits(v.num), nil
	case KindFloat:
		return float64(math.Float32frombits(uint32(v.num))), nil
	default:
		return 0, fmt.Errorf("mmdb: cannot decode %s into float", v.Kind())
	}
}
