package load

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"reflect"
	"slices"
	"strings"
	"sync"
)

// The cache has a format of its own. It knows the types, so an entry does not describe them: any
// change to a stored type has to raise facts.Version, which is part of every key. A type cannot
// contain itself. A struct starts with one bit for each field, and fields with their zero value
// have no more than that. Each different string stands once, and all of them together at the end,
// so that reading an entry takes one allocation for them.
//
//	entry   = length of values, values, strings
//	struct  = bits, the fields that are not zero
//	string  = 0 and the length of the next new one, or n for the n-th that came before
//	slice   = length + 1 and the elements, 0 for nil

// codec writes and reads values of one type.
type codec struct {
	encode func(*encoder, reflect.Value)
	decode func(*decoder, reflect.Value)
}

type encoder struct {
	values  []byte
	strings []byte
	known   map[string]uint64
}

// encoders are used again, so that their buffers do not have to grow for each entry.
var encoders = sync.Pool{New: func() any { return &encoder{known: map[string]uint64{}} }}

type decoder struct {
	values  []byte
	strings string
	known   []string
	broken  bool
}

var errBroken = errors.New("broken cache entry")

// marshal turns what v points to into an entry.
func marshal(v any) []byte {
	e := encoders.Get().(*encoder)
	defer encoders.Put(e)
	e.values, e.strings = e.values[:0], e.strings[:0]
	clear(e.known)
	value := reflect.ValueOf(v).Elem()
	codecOf(value.Type()).encode(e, value)
	out := binary.AppendUvarint(make([]byte, 0, binary.MaxVarintLen64+len(e.values)+len(e.strings)), uint64(len(e.values)))
	return append(append(out, e.values...), e.strings...)
}

// unmarshal reads an entry into what v points to, which must be zero, and is again after an error.
func unmarshal(data []byte, v any) error {
	size, n := binary.Uvarint(data)
	if n <= 0 || size > uint64(len(data)-n) {
		return errBroken
	}
	data = data[n:]
	d := &decoder{values: data[:size], strings: string(data[size:])}
	value := reflect.ValueOf(v).Elem()
	codecOf(value.Type()).decode(d, value)
	if d.broken || len(d.values) > 0 {
		value.SetZero()
		return errBroken
	}
	return nil
}

func (e *encoder) uint(n uint64) { e.values = binary.AppendUvarint(e.values, n) }

func (d *decoder) uint() uint64 {
	if len(d.values) > 0 && d.values[0] < 0x80 {
		n := d.values[0]
		d.values = d.values[1:]
		return uint64(n)
	}
	n, size := binary.Uvarint(d.values)
	if size <= 0 {
		d.broken, d.values = true, nil
		return 0
	}
	d.values = d.values[size:]
	return n
}

// length reads the length of a list, whose elements take a byte or more each.
func (d *decoder) length() int {
	n := d.uint()
	if n > uint64(len(d.values)) {
		d.broken, d.values = true, nil
		return 0
	}
	return int(n)
}

func (e *encoder) string(s string) {
	if n, ok := e.known[s]; ok {
		e.uint(n)
		return
	}
	e.known[s] = uint64(len(e.known)) + 1
	e.uint(0)
	e.uint(uint64(len(s)))
	e.strings = append(e.strings, s...)
}

func (d *decoder) string() string {
	if n := d.uint(); n > uint64(len(d.known)) {
		d.broken = true
		return ""
	} else if n > 0 {
		return d.known[n-1]
	}
	n := d.uint()
	if n > uint64(len(d.strings)) {
		d.broken = true
		return ""
	}
	s := d.strings[:n]
	d.strings = d.strings[n:]
	d.known = append(d.known, s)
	return s
}

// codecs holds a *codec for each type that was seen.
var codecs sync.Map

func codecOf(t reflect.Type) *codec {
	if c, ok := codecs.Load(t); ok {
		return c.(*codec)
	}
	c, _ := codecs.LoadOrStore(t, newCodec(t))
	return c.(*codec)
}

func newCodec(t reflect.Type) *codec {
	switch t.Kind() {
	case reflect.Bool:
		return &codec{
			func(e *encoder, v reflect.Value) {
				n := uint64(0)
				if v.Bool() {
					n = 1
				}
				e.uint(n)
			},
			func(d *decoder, v reflect.Value) { v.SetBool(d.uint() != 0) },
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return &codec{
			func(e *encoder, v reflect.Value) { n := v.Int(); e.uint(uint64(n<<1) ^ uint64(n>>63)) },
			func(d *decoder, v reflect.Value) { n := d.uint(); v.SetInt(int64(n>>1) ^ -int64(n&1)) },
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return &codec{
			func(e *encoder, v reflect.Value) { e.uint(v.Uint()) },
			func(d *decoder, v reflect.Value) { v.SetUint(d.uint()) },
		}
	case reflect.String:
		return &codec{
			func(e *encoder, v reflect.Value) { e.string(v.String()) },
			func(d *decoder, v reflect.Value) { v.SetString(d.string()) },
		}
	case reflect.Struct:
		return structCodec(t)
	case reflect.Slice:
		return sliceCodec(t)
	case reflect.Array:
		elem := codecOf(t.Elem())
		return &codec{
			func(e *encoder, v reflect.Value) {
				for i := range v.Len() {
					elem.encode(e, v.Index(i))
				}
			},
			func(d *decoder, v reflect.Value) {
				for i := range v.Len() {
					elem.decode(d, v.Index(i))
				}
			},
		}
	case reflect.Pointer: // nil never gets here: it is the zero value of a field
		return &codec{
			func(e *encoder, v reflect.Value) { codecOf(t.Elem()).encode(e, v.Elem()) },
			func(d *decoder, v reflect.Value) {
				p := reflect.New(t.Elem())
				codecOf(t.Elem()).decode(d, p.Elem())
				v.Set(p)
			},
		}
	case reflect.Map:
		return mapCodec(t)
	default:
		panic(fmt.Sprintf("the cache cannot hold a %s", t))
	}
}

func structCodec(t reflect.Type) *codec {
	fields := make([]*codec, t.NumField())
	for i := range fields {
		if !t.Field(i).IsExported() {
			panic(fmt.Sprintf("the cache cannot hold the field %s of %s", t.Field(i).Name, t))
		}
		fields[i] = codecOf(t.Field(i).Type)
	}
	size := (len(fields) + 7) / 8
	return &codec{
		func(e *encoder, v reflect.Value) {
			at := len(e.values)
			e.values = append(e.values, make([]byte, size)...)
			for i, f := range fields {
				field := v.Field(i)
				if field.IsZero() {
					continue
				}
				e.values[at+i/8] |= 1 << (i % 8)
				if field.Kind() != reflect.Bool { // the bit says it
					f.encode(e, field)
				}
			}
		},
		func(d *decoder, v reflect.Value) {
			if len(d.values) < size {
				d.broken, d.values = true, nil
				return
			}
			set := d.values[:size]
			d.values = d.values[size:]
			for i, b := range set {
				for ; b != 0; b &= b - 1 {
					at := i*8 + bits.TrailingZeros8(b)
					if at >= len(fields) {
						d.broken = true
						return
					}
					if field := v.Field(at); field.Kind() == reflect.Bool {
						field.SetBool(true)
					} else {
						fields[at].decode(d, field)
					}
				}
			}
		},
	}
}

func sliceCodec(t reflect.Type) *codec {
	if t.Elem().Kind() == reflect.Uint8 {
		return &codec{
			func(e *encoder, v reflect.Value) {
				e.uint(uint64(v.Len()))
				e.values = append(e.values, v.Bytes()...)
			},
			func(d *decoder, v reflect.Value) {
				n := d.length()
				v.SetBytes(slices.Clone(d.values[:n]))
				d.values = d.values[n:]
			},
		}
	}
	elem := codecOf(t.Elem())
	return &codec{
		func(e *encoder, v reflect.Value) {
			if v.IsNil() {
				e.uint(0)
				return
			}
			e.uint(uint64(v.Len()) + 1)
			for i := range v.Len() {
				elem.encode(e, v.Index(i))
			}
		},
		func(d *decoder, v reflect.Value) {
			n := d.uint()
			if n == 0 {
				return
			}
			if n--; n > uint64(len(d.values)) { // each element takes a byte or more
				d.broken, d.values = true, nil
				return
			}
			list := reflect.MakeSlice(t, int(n), int(n))
			for i := range int(n) {
				elem.decode(d, list.Index(i))
			}
			v.Set(list)
		},
	}
}

// mapCodec is for maps from strings.
func mapCodec(t reflect.Type) *codec {
	elem := codecOf(t.Elem())
	return &codec{
		func(e *encoder, v reflect.Value) {
			keys := v.MapKeys()
			slices.SortFunc(keys, func(a, b reflect.Value) int { return strings.Compare(a.String(), b.String()) })
			e.uint(uint64(len(keys)))
			for _, k := range keys {
				e.string(k.String())
				elem.encode(e, v.MapIndex(k))
			}
		},
		func(d *decoder, v reflect.Value) {
			n := d.length()
			m := reflect.MakeMapWithSize(t, n)
			for range n {
				k, x := reflect.New(t.Key()).Elem(), reflect.New(t.Elem()).Elem()
				k.SetString(d.string())
				elem.decode(d, x)
				m.SetMapIndex(k, x)
			}
			v.Set(m)
		},
	}
}
