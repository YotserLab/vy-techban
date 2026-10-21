package platform

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics returns the Prometheus scrape handler. Mount as
// mux.Handle("GET /metrics", platform.Metrics()).
func Metrics() http.Handler {
	return promhttp.Handler()
}
