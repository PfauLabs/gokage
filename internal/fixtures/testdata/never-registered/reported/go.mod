module example.com/till

go 1.24

require (
	github.com/prometheus/client_golang v0.0.0
	github.com/spf13/cobra v0.0.0
)

replace (
	github.com/prometheus/client_golang => ./lib/prometheus
	github.com/spf13/cobra => ./lib/cobra
)
