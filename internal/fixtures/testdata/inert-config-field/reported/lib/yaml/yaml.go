// Package yaml has the part of the real one that the example needs.
package yaml

import "io"

// Marshal writes a value.
func Marshal(in any) ([]byte, error) { return nil, nil }

// Unmarshal reads a value.
func Unmarshal(in []byte, out any) error { return nil }

// Decoder reads values.
type Decoder struct{ strict bool }

// NewDecoder reads from r.
func NewDecoder(r io.Reader) *Decoder { return &Decoder{} }

// KnownFields refuses unknown keys.
func (d *Decoder) KnownFields(enable bool) { d.strict = enable }

// Decode reads one.
func (d *Decoder) Decode(v any) error { return nil }
