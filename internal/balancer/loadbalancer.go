package balancer

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"sync"
	"time"
)

var ErrNoHealthyBackends = errors.New("no healthy backends found")

// Strategy is an interface representing load balancing strategy.
type Strategy interface {
	// Balancing logic method for a given strategy.
	// Returns chosen backend and an error.
	Balance([]*Backend) (*Backend, error)
}

type LoadBalancer struct {
	backends []*Backend
	strategy Strategy
	mu       sync.RWMutex
}

func New(backends []*Backend, strategy Strategy) *LoadBalancer {
	lb := &LoadBalancer{
		backends: backends,
		strategy: strategy,
	}

	return lb
}

func (lb *LoadBalancer) SetStrategy(strategy Strategy) {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	lb.strategy = strategy
}

func (lb *LoadBalancer) NextBackend() (*Backend, error) {
	lb.mu.RLock()
	defer lb.mu.RUnlock()
	return lb.strategy.Balance(lb.backends)
}

func (lb *LoadBalancer) StartHealthCheck(ctx context.Context, interval time.Duration, timeout time.Duration) {
	client := &http.Client{
		Timeout: timeout,
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			lb.mu.RLock()
			backends := slices.Clone(lb.backends)
			lb.mu.RUnlock()
			for _, backend := range backends {
				if ctx.Err() != nil {
					return
				}
				checkBackend(ctx, client, backend)

			}
		case <-ctx.Done():
			return
		}
	}
}

func checkBackend(ctx context.Context, client *http.Client, backend *Backend) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, backend.URL.JoinPath("/readyz").String(), http.NoBody)
	if err != nil {
		if ctx.Err() == nil {
			backend.SetAlive(false)
		}
		return
	}

	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() == nil {
			backend.SetAlive(false)
		}
		return
	}

	defer func() {
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}()

	backend.SetAlive(resp.StatusCode == http.StatusOK)
}
