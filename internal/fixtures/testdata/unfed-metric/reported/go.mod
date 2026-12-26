module example.com/orders

go 1.24

require github.com/prometheus/client_golang v1.23.0

replace github.com/prometheus/client_golang => ./lib/prometheus
