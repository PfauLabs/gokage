package cart

// Desk serves one customer at a time.
type Desk struct {
	customer string
	served   int
}

// Serve takes the next customer.
func (d *Desk) Serve(name string) int {
	d.customer = name
	d.served++
	return d.served + len(d.customer)
}

// Customer shows a field to a test, which could name the field as well.
func (d *Desk) Customer() string { return d.customer }

// FakeBank is in use by the tests of package main, and lives with the real thing.
type FakeBank struct {
	answer string
	asked  int
}

// Ask gives the answer.
func (f *FakeBank) Ask() string { return f.answer }

// SetAnswer is the only way to give one, even if no test needs it yet.
func (f *FakeBank) SetAnswer(text string) { f.answer = text }
