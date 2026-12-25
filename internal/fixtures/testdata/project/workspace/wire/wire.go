// Package wire is a library of the same workspace. App uses Encode; Decode and Message.Len are
// left alone, because another module could import the package.
package wire

import "example.com/chat/app/limits"

// Message is what goes over the wire.
type Message struct{ Text string }

// Len counts bytes.
func (m Message) Len() int { return len(m.Text) }

// Encode writes a message.
func Encode(m Message) []byte { return append([]byte{byte(min(m.Len(), limits.Max))}, m.Text...) }

// Decode reads one.
func Decode(data []byte) Message { return Message{Text: string(data[1:])} }

func checksum(data []byte) (sum byte) {
	for _, b := range data {
		sum += b
	}
	return sum
}
