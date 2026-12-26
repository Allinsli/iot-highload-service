package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/pprof"
	"os"
	"regexp"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
)

type Job struct {
	ctx    context.Context
	metric Metric
	result chan JobResult
}

type JobResult struct {
	analysis Analysis
	err      error
}

type Service struct {
	store *Store
	jobs  chan Job
}

var devicePattern = regexp.MustCompile(
	`^[a-zA-Z0-9_-]{1,48}$`,
)

func (s *Service) worker() {
	for job := range s.jobs {
		result, err := s.store.Append(
			job.ctx, job.metric,
		)

		if err == nil {
			events.Inc()

			if result.Anomaly {
				anomalies.Inc()
				log.Printf(
					"Anomaly: device=%s CPU=%.2f RPS=%.2f zCPU=%.2f zRPS=%.2f",
					result.Device,
					result.CPU,
					result.RPS,
					result.ZCPU,
					result.ZRPS,
				)
			}
		}

		job.result <- JobResult{
			analysis: result,
			err:      err,
		}
	}
}

func (s *Service) handler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(
		r.Context(), 3*time.Second,
	)
	defer cancel()

	var result Analysis
	var err error

	switch r.Method {

	case http.MethodPost:
		var metric Metric

		r.Body = http.MaxBytesReader(w, r.Body, 4096)

		if err := json.NewDecoder(r.Body).Decode(&metric); err != nil {
			http.Error(w, "Invalid JSON", 400)
			return
		}

		if !devicePattern.MatchString(metric.Device) ||
			metric.Timestamp.IsZero() ||
			metric.CPU < 0 || metric.CPU > 100 ||
			metric.RPS < 0 || metric.RPS > 1e9 {

			http.Error(w, "Invalid metric", 400)
			return
		}

		response := make(chan JobResult, 1)

		select {
		case s.jobs <- Job{ctx, metric, response}:
		case <-ctx.Done():
			http.Error(w, "Queue timeout", 503)
			return
		}

		select {
		case job := <-response:
			result, err = job.analysis, job.err
		case <-ctx.Done():
			http.Error(w, "Analysis timeout", 503)
			return
		}

	case http.MethodGet:
		device := r.URL.Query().Get("device")

		if !devicePattern.MatchString(device) {
			http.Error(w, "Invalid device", 400)
			return
		}

		bypass := r.URL.Query().Get("cache") == "off"

		var hit bool

		result, hit, err = s.store.Latest(
			ctx, device, bypass,
		)

		if err == nil {
			switch {
			case bypass:
				cacheRequests.WithLabelValues("bypass").Inc()
			case hit:
				cacheRequests.WithLabelValues("hit").Inc()
			default:
				cacheRequests.WithLabelValues("miss").Inc()
			}
		}

	default:
		http.Error(w, "Method not allowed", 405)
		return
	}

	if errors.Is(err, redis.Nil) {
		http.Error(w, "Device not found", 404)
		return
	}

	if err != nil {
		log.Println(err)
		http.Error(w, "Analysis unavailable", 503)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func main() {
	address := os.Getenv("REDIS_ADDR")

	if address == "" {
		address = "localhost:6379"
	}

	db := redis.NewClient(&redis.Options{
		Addr:     address,
		PoolSize: 64,
	})

	service := &Service{
		store: &Store{db: db},
		jobs:  make(chan Job, 512),
	}

	for i := 0; i < 32; i++ {
		go service.worker()
	}

	router := http.NewServeMux()

	router.HandleFunc(
		"/analyze",
		instrument("/analyze", service.handler),
	)

	router.Handle("/metrics", promhttp.Handler())

	router.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(
			r.Context(), time.Second,
		)
		defer cancel()

		if err := db.Ping(ctx).Err(); err != nil {
			http.Error(w, "Redis unavailable", 503)
			return
		}

		fmt.Fprintln(w, "OK")
	})

	debug := http.NewServeMux()

	debug.HandleFunc("/debug/pprof/", pprof.Index)
	debug.HandleFunc("/debug/pprof/profile", pprof.Profile)

	go func() {
		log.Println(http.ListenAndServe(":6060", debug))
	}()

	log.Println("IoT Analytics service started on port 8080")

	log.Fatal((&http.Server{
		Addr:              ":8080",
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}).ListenAndServe())
}