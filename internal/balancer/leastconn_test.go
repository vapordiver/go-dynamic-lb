package balancer

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestLeastConnHappyPath(t *testing.T) {
	amountBackends := 3
	backends := createBackends(t, amountBackends)
	lc := &LeastConnections{}

	totalRounds := 2 * amountBackends
	for idx := range totalRounds {
		res, err := lc.Balance(backends)
		if err != nil {
			t.Fatalf("Balance() returned an error: %v", err)
		}

		expectedBackend := backends[idx%amountBackends]
		if res != expectedBackend {
			t.Errorf("Expected backend %s, got %s", expectedBackend.URL, res.URL)
		}
		res.IncConns()
	}
}

// Results should be: third and then second
func TestLeastConnLogic(t *testing.T) {
	amountBackends := 3
	backends := createBackends(t, amountBackends)
	lc := &LeastConnections{}

	backends[0].IncConns()
	backends[0].IncConns()
	backends[0].IncConns()

	backends[1].IncConns()
	backends[1].IncConns()

	backends[2].IncConns()

	res, err := lc.Balance(backends)
	if err != nil {
		t.Fatalf("Balance() returned an error: %v", err)
	}
	expectedBackend := backends[2]
	if res != expectedBackend {
		t.Fatalf("Expected backend %s, got %s", expectedBackend.URL, res.URL)
	}

	res.IncConns()

	res, err = lc.Balance(backends)
	if err != nil {
		t.Fatalf("Balance() returned an error: %v", err)
	}
	expectedBackend = backends[1]
	if res != expectedBackend {
		t.Fatalf("Expected backend %s, got %s", expectedBackend.URL, res.URL)
	}
}

func TestLeastConnSkipsUnhealthy(t *testing.T) {
	amountBackends := 3
	backends := createBackends(t, amountBackends)
	lc := &LeastConnections{}

	unhealthyBackendIdx := 1
	backends[unhealthyBackendIdx].SetAlive(false)

	totalRounds := 2 * amountBackends
	for range totalRounds {
		res, err := lc.Balance(backends)
		if err != nil {
			t.Fatalf("Balance() returned an error: %v", err)
		}

		unhealthyBackend := backends[unhealthyBackendIdx]
		if res == unhealthyBackend {
			t.Error("Least connections chose unhealthy backend")
		} else {
			res.IncConns()
		}
	}
}

func TestLeastConnNoHealthyBackends(t *testing.T) {
	amountBackends := 3
	unhealthyBackends := createBackends(t, amountBackends)
	lc := &LeastConnections{}

	for _, backend := range unhealthyBackends {
		backend.SetAlive(false)
	}

	var emptyBackends []*Backend

	testCases := []struct {
		name     string
		backends []*Backend
	}{
		{"Empty backends list", emptyBackends},
		{"Unhealthy backends list", unhealthyBackends},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := lc.Balance(tc.backends)
			if err == nil {
				t.Error("Expected error ErrNoHealthyBackends, got nil")
			}
			if res != nil {
				t.Errorf("Expected nil Backend, got %v", res)
			}
			if !errors.Is(err, ErrNoHealthyBackends) {
				t.Errorf("Expected error ErrNoHealthyBackends, got %v", err)
			}
		})
	}
}

func TestLeastConnConcurrent(t *testing.T) {
	amountBackends := 3
	backends := createBackends(t, amountBackends)
	lc := &LeastConnections{}

	var hits atomic.Int32

	var wg sync.WaitGroup

	const goroutines = 100
	const iterations = 10

	wg.Add(goroutines)
	for range goroutines {
		go func() {
			defer wg.Done()
			for range iterations {
				res, err := lc.Balance(backends)
				if err != nil {
					t.Errorf("Balance() returned an error: %v", err)
					return
				}
				res.IncConns()
				hits.Add(1)
				res.DecConns()
			}
		}()
	}

	wg.Wait()

	expectedHits := goroutines * iterations
	totalHits := hits.Load()
	if totalHits != int32(expectedHits) {
		t.Errorf("Total amount of hits doesn't match, expected %d, got %d", expectedHits, totalHits)
	}

	for _, backend := range backends {
		conns := backend.ActiveConns()
		if conns != 0 {
			t.Errorf("Expected backend conns to be 0, got %d (%s)", conns, backend.URL)
		}
	}
}
