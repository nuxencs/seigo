package providers

import (
	"context"
	"sync"
	"time"
)

type requestMetricsContextKey struct{}

type RequestMetrics struct {
	mu              sync.Mutex
	requests        int
	responseBytes   int64
	requestDuration time.Duration
	activeDuration  time.Duration
	activeStartedAt time.Time
	activeRequests  int
	maxConcurrent   int
}

type RequestMetricsSnapshot struct {
	Requests        int
	ResponseBytes   int64
	RequestDuration time.Duration
	ActiveDuration  time.Duration
	MaxConcurrent   int
}

func NewRequestMetrics() *RequestMetrics {
	return &RequestMetrics{}
}

func WithRequestMetrics(ctx context.Context, metrics *RequestMetrics) context.Context {
	if metrics == nil {
		return ctx
	}
	return context.WithValue(ctx, requestMetricsContextKey{}, metrics)
}

func (metrics *RequestMetrics) Snapshot() RequestMetricsSnapshot {
	metrics.mu.Lock()
	defer metrics.mu.Unlock()
	activeDuration := metrics.activeDuration
	if metrics.activeRequests > 0 {
		activeDuration += time.Since(metrics.activeStartedAt)
	}
	return RequestMetricsSnapshot{
		Requests:        metrics.requests,
		ResponseBytes:   metrics.responseBytes,
		RequestDuration: metrics.requestDuration,
		ActiveDuration:  activeDuration,
		MaxConcurrent:   metrics.maxConcurrent,
	}
}

func beginRequestMetrics(ctx context.Context) func(int64) {
	metrics, _ := ctx.Value(requestMetricsContextKey{}).(*RequestMetrics)
	if metrics == nil {
		return func(int64) {}
	}
	startedAt := time.Now()
	metrics.mu.Lock()
	metrics.requests++
	if metrics.activeRequests == 0 {
		metrics.activeStartedAt = startedAt
	}
	metrics.activeRequests++
	metrics.maxConcurrent = max(metrics.maxConcurrent, metrics.activeRequests)
	metrics.mu.Unlock()
	return func(responseBytes int64) {
		completedAt := time.Now()
		metrics.mu.Lock()
		metrics.responseBytes += responseBytes
		metrics.requestDuration += completedAt.Sub(startedAt)
		metrics.activeRequests--
		if metrics.activeRequests == 0 {
			metrics.activeDuration += completedAt.Sub(metrics.activeStartedAt)
		}
		metrics.mu.Unlock()
	}
}
