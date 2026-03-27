package observability

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Metrics struct {
	HTTPRequestsTotal   *prometheus.CounterVec
	HTTPRequestDuration *prometheus.HistogramVec
	PVZCreatedTotal     prometheus.Counter
	ReceptionsCreated   prometheus.Counter
	ProductsAdded       prometheus.Counter
	reg                 prometheus.Gatherer
}

type Registry interface {
	prometheus.Registerer
	prometheus.Gatherer
}

func NewMetrics(reg Registry) *Metrics {
	m := &Metrics{
		HTTPRequestsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests",
		}, []string{"method", "route", "status"}),
		HTTPRequestDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration",
			Buckets: prometheus.DefBuckets,
		}, []string{"method", "route", "status"}),
		PVZCreatedTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "pvz_created_total",
			Help: "Total created PVZ",
		}),
		ReceptionsCreated: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "receptions_created_total",
			Help: "Total created receptions",
		}),
		ProductsAdded: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "products_added_total",
			Help: "Total added products",
		}),
		reg: reg,
	}
	reg.MustRegister(m.HTTPRequestsTotal, m.HTTPRequestDuration, m.PVZCreatedTotal, m.ReceptionsCreated, m.ProductsAdded)
	return m
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.reg, promhttp.HandlerOpts{})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(statusCode int) {
	r.status = statusCode
	r.ResponseWriter.WriteHeader(statusCode)
}

func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(rec, r)
		status := strconv.Itoa(rec.status)
		route := r.URL.Path
		m.HTTPRequestsTotal.WithLabelValues(r.Method, route, status).Inc()
		m.HTTPRequestDuration.WithLabelValues(r.Method, route, status).Observe(time.Since(start).Seconds())
	})
}
