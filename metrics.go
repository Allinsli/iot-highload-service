package main

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	requests = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "iot_http_requests_total",
			Help: "Total HTTP requests",
		},
		[]string{"method", "endpoint", "status"},
	)

	latency = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name: "iot_http_request_duration_seconds",
			Help: "HTTP request duration",
		},
		[]string{"method", "endpoint"},
	)

	anomalies = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "iot_anomalies_total",
			Help: "Detected anomalies",
		},
	)

	events = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "iot_events_total",
			Help: "Analyzed events",
		},
	)

	cacheRequests = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "iot_cache_requests_total",
			Help: "Redis cache requests",
		},
		[]string{"result"},
	)
)

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func instrument(
	path string,
	handler http.HandlerFunc,
) http.HandlerFunc {

	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		sw := &statusWriter{
			ResponseWriter: w,
			status:         200,
		}

		handler(sw, r)

		requests.WithLabelValues(
			r.Method,
			path,
			strconv.Itoa(sw.status),
		).Inc()

		latency.WithLabelValues(
			r.Method, path,
		).Observe(time.Since(start).Seconds())
	}
}