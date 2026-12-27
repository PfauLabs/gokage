// Command till counts money.
package main

import (
	"fmt"
	"os"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/spf13/cobra"
)

var (
	sold = prometheus.NewCounter(prometheus.CounterOpts{Name: "till_sold_total"})
	// refunded counts, and nobody has registered it.
	refunded = prometheus.NewCounter(prometheus.CounterOpts{Name: "till_refunded_total"})
)

var (
	rootCmd = &cobra.Command{Use: "till"}
	sellCmd = &cobra.Command{Use: "sell", Run: sell}
	// refundCmd has its flags, and nobody can call it.
	refundCmd = &cobra.Command{Use: "refund", Run: refund}
)

func init() {
	prometheus.MustRegister(sold)
	rootCmd.AddCommand(sellCmd)
	sellCmd.MarkFlagRequired("item")
	refundCmd.MarkFlagRequired("item")
}

func sell(*cobra.Command, []string) {
	sold.Inc()
	fmt.Println("sold")
}

func refund(*cobra.Command, []string) {
	refunded.Inc()
	fmt.Println("refunded")
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
