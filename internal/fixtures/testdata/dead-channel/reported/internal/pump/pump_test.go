package pump

import "testing"

func TestRun(t *testing.T) {
	p := New(nil)
	close(p.stop)
	p.Run()
	if _, ok := <-p.done; ok {
		t.Error("still running")
	}
}
