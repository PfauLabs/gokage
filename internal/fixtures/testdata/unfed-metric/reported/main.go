// Command orders counts what it does. Nothing counts the orders that failed, neither with the
// variable nor with the field. The others get their values directly, through a function and from a
// list.
package main

import "github.com/prometheus/client_golang/prometheus"

var (
	placed = prometheus.NewCounter(prometheus.CounterOpts{Name: "orders_placed_total"})
	failed = prometheus.NewCounter(prometheus.CounterOpts{Name: "orders_failed_total"})
	lost   = prometheus.NewCounter(prometheus.CounterOpts{Name: "orders_lost_total"})
)

type metrics struct {
	byShop   *prometheus.CounterVec
	failures *prometheus.CounterVec
}

func newMetrics() *metrics {
	m := &metrics{
		byShop:   prometheus.NewCounterVec(prometheus.CounterOpts{Name: "orders_by_shop_total"}, []string{"shop"}),
		failures: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "orders_failures_total"}, []string{"shop"}),
	}
	prometheus.MustRegister(m.byShop, m.failures)
	return m
}

func main() {
	prometheus.MustRegister(placed, failed, lost)
	m := newMetrics()
	placed.Inc()
	m.byShop.WithLabelValues("a").Inc()
	add(lost)
}

func add(c prometheus.Counter) { c.Inc() }
