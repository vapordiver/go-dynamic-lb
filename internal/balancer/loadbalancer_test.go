package balancer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func waitForAlive(t *testing.T, backend *Backend, expectedStatus bool, timeout time.Duration) {
	t.Helper()
	healthCheckTimeout := time.After(timeout)
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-healthCheckTimeout:
			t.Fatalf("Backend status was not changed before the timeout (%s)", timeout)
		case <-ticker.C:
			backendStatus := backend.IsAlive()
			if backendStatus == expectedStatus {
				return
			}
		}
	}
}

func TestStrategyChange(t *testing.T) {
	amountBackends := 3
	backends := createBackends(t, amountBackends)
	lb := New(backends, &RoundRobin{})

	backends[1].IncConns()

	expectedBackend := backends[0]
	res, err := lb.NextBackend()
	if err != nil {
		t.Fatalf("Strategy returned an error: %v", err)
	}
	if res != expectedBackend {
		t.Fatalf("Expected backend %s, got %s", expectedBackend.URL, res.URL)
	}
	res.IncConns()

	lb.SetStrategy(&LeastConnections{})
	expectedBackend = backends[2]
	res, err = lb.NextBackend()
	if err != nil {
		t.Fatalf("Strategy returned an error: %v", err)
	}
	if res != expectedBackend {
		t.Fatalf("Expected backend %s, got %s", expectedBackend.URL, res.URL)
	}
}

func TestStrategyChangeConcurrent(t *testing.T) {
	amountBackends := 3
	backends := createBackends(t, amountBackends)
	var currentStrategy Strategy
	currentStrategy = &RoundRobin{}
	lb := New(backends, currentStrategy)

	var wg sync.WaitGroup

	const goroutines = 100
	const iterations = 10

	ctxSwitcher, stopSwitcher := context.WithCancel(context.Background())
	defer stopSwitcher()
	ticker := time.NewTicker(50 * time.Microsecond)
	defer ticker.Stop()

	go func() {
		for {
			select {
			case <-ticker.C:
				switch currentStrategy.(type) {
				case *RoundRobin:
					currentStrategy = &LeastConnections{}
					lb.SetStrategy(currentStrategy)
				case *LeastConnections:
					currentStrategy = &RoundRobin{}
					lb.SetStrategy(currentStrategy)
				}
			case <-ctxSwitcher.Done():
				return
			}

		}
	}()

	wg.Add(goroutines)
	for range goroutines {
		go func() {
			defer wg.Done()
			for range iterations {
				res, err := lb.NextBackend()
				if err != nil {
					t.Errorf("NextBackend() returned an error: %v", err)
					return
				}
				res.IncConns()
			}
		}()
	}

	wg.Wait()
	stopSwitcher()
	ticker.Stop()
}

func TestHealthCheck(t *testing.T) {
	var status atomic.Bool
	expectedStatus := false
	status.Store(expectedStatus)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" {
			t.Errorf("Got wrong request Path, expected: /readyz, got %s", r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if isAlive := status.Load(); isAlive {
			w.WriteHeader(http.StatusOK)
		} else {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer ts.Close()

	targetURL, _ := url.Parse(ts.URL)
	backends := []*Backend{NewBackend(targetURL)}
	lb := New(backends, &LeastConnections{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		lb.StartHealthCheck(ctx, 20*time.Millisecond, 2*time.Second)
	}()

	healthCheckDuration := 2 * time.Second

	waitForAlive(t, backends[0], expectedStatus, healthCheckDuration)

	expectedStatus = true
	status.Store(expectedStatus)
	waitForAlive(t, backends[0], expectedStatus, healthCheckDuration)

	ts.Close()

	expectedStatus = false
	waitForAlive(t, backends[0], expectedStatus, healthCheckDuration)

	cancel()
	routineDuration := 3 * time.Second
	routineTimeout := time.After(routineDuration)
	select {
	case <-done:
	case <-routineTimeout:
		t.Fatalf("StartHealthCheck goroutine didn't stop before the timeout (%s)", routineDuration)
	}
}
