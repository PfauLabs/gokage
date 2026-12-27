// Package prometheus has the names that the rule knows, and no metrics.
package prometheus

type Collector interface{ Collect() }

type CounterOpts struct{ Name string }

type Counter interface {
	Collector
	Inc()
}

type counter struct{}

func (counter) Collect() {}
func (counter) Inc()     {}

func NewCounter(CounterOpts) Counter { return counter{} }

type CounterVec struct{}

func (*CounterVec) Collect()                          {}
func (*CounterVec) WithLabelValues(...string) Counter { return counter{} }

func NewCounterVec(CounterOpts, []string) *CounterVec { return &CounterVec{} }

func MustRegister(...Collector) {}
