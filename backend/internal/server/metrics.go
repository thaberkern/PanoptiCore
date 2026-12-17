package server

import (
	"fmt"
	"net/http"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/panopticore/panopticore/backend/internal/cache"
	"github.com/panopticore/panopticore/backend/internal/domain"
)

type metricsCollector struct {
	requestsTotal atomic.Uint64
	errorsTotal   atomic.Uint64
	durationSumMs atomic.Uint64
	bucketLt50ms  atomic.Uint64
	bucketLt150ms atomic.Uint64
	bucketLt300ms atomic.Uint64
	bucketLt600ms atomic.Uint64
	bucketInf     atomic.Uint64
}

type statusCapturingWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusCapturingWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func withMetrics(mc *metricsCollector, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusCapturingWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)

		elapsedMs := uint64(time.Since(start).Milliseconds())
		mc.requestsTotal.Add(1)
		mc.durationSumMs.Add(elapsedMs)
		if sw.status >= 400 {
			mc.errorsTotal.Add(1)
		}
		if elapsedMs <= 50 {
			mc.bucketLt50ms.Add(1)
		}
		if elapsedMs <= 150 {
			mc.bucketLt150ms.Add(1)
		}
		if elapsedMs <= 300 {
			mc.bucketLt300ms.Add(1)
		}
		if elapsedMs <= 600 {
			mc.bucketLt600ms.Add(1)
		}
		mc.bucketInf.Add(1)
	})
}

func handlePrometheusMetrics(mc *metricsCollector, c cache.Cache) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		hits, misses := c.Stats()

		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = fmt.Fprintf(w,
			"# HELP panopticore_http_requests_total Total HTTP requests processed.\n"+
				"# TYPE panopticore_http_requests_total counter\n"+
				"panopticore_http_requests_total %d\n"+
				"# HELP panopticore_http_errors_total Total HTTP responses with status >= 400.\n"+
				"# TYPE panopticore_http_errors_total counter\n"+
				"panopticore_http_errors_total %d\n"+
				"# HELP panopticore_http_request_duration_ms_bucket HTTP request latency histogram in ms.\n"+
				"# TYPE panopticore_http_request_duration_ms_bucket histogram\n"+
				"panopticore_http_request_duration_ms_bucket{le=\"50\"} %d\n"+
				"panopticore_http_request_duration_ms_bucket{le=\"150\"} %d\n"+
				"panopticore_http_request_duration_ms_bucket{le=\"300\"} %d\n"+
				"panopticore_http_request_duration_ms_bucket{le=\"600\"} %d\n"+
				"panopticore_http_request_duration_ms_bucket{le=\"+Inf\"} %d\n"+
				"panopticore_http_request_duration_ms_sum %d\n"+
				"panopticore_http_request_duration_ms_count %d\n"+
				"# HELP panopticore_cache_hits_total Total cache hits.\n"+
				"# TYPE panopticore_cache_hits_total counter\n"+
				"panopticore_cache_hits_total %d\n"+
				"# HELP panopticore_cache_misses_total Total cache misses.\n"+
				"# TYPE panopticore_cache_misses_total counter\n"+
				"panopticore_cache_misses_total %d\n"+
				"# HELP go_goroutines Number of active goroutines.\n"+
				"# TYPE go_goroutines gauge\n"+
				"go_goroutines %d\n"+
				"# HELP go_memstats_alloc_bytes Bytes of allocated heap objects.\n"+
				"# TYPE go_memstats_alloc_bytes gauge\n"+
				"go_memstats_alloc_bytes %d\n",
			mc.requestsTotal.Load(),
			mc.errorsTotal.Load(),
			mc.bucketLt50ms.Load(),
			mc.bucketLt150ms.Load(),
			mc.bucketLt300ms.Load(),
			mc.bucketLt600ms.Load(),
			mc.bucketInf.Load(),
			mc.durationSumMs.Load(),
			mc.requestsTotal.Load(),
			hits,
			misses,
			runtime.NumGoroutine(),
			mem.Alloc,
		)
	}
}

// asyncJobRegistry manages asynchronous background jobs (SPEC-0013).
type asyncJobRegistry struct {
	mu   sync.RWMutex
	jobs map[string]domain.AsyncJob
}

func newAsyncJobRegistry() *asyncJobRegistry {
	return &asyncJobRegistry{jobs: make(map[string]domain.AsyncJob)}
}

func (r *asyncJobRegistry) create(jobType, createdBy string) domain.AsyncJob {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	job := domain.AsyncJob{
		ID:        uuid.NewString(),
		JobType:   jobType,
		Status:    "pending",
		Result:    map[string]any{},
		CreatedBy: createdBy,
		CreatedAt: now,
		UpdatedAt: now,
	}
	r.jobs[job.ID] = job
	return job
}

func (r *asyncJobRegistry) update(job domain.AsyncJob) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job.UpdatedAt = time.Now().UTC()
	r.jobs[job.ID] = job
}

func (r *asyncJobRegistry) get(id string) (domain.AsyncJob, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	j, ok := r.jobs[id]
	return j, ok
}
