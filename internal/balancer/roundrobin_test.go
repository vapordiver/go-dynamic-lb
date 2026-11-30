package balancer

import (
	"errors"
	"fmt"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
)

func createBackends(t *testing.T, amount int) []*Backend {
	t.Helper()
	backends := make([]*Backend, amount)
	for idx := range backends {
		u, _ := url.Parse(fmt.Sprintf("http://backend-%d", idx))
		backends[idx] = NewBackend(u)
	}

	return backends
}

func TestRoundRobinHappyPath(t *testing.T) {
	amountBackends := 3
	backends := createBackends(t, amountBackends)
	rr := &RoundRobin{}

	totalRounds := 2 * amountBackends
	for idx := range totalRounds {
		res, err := rr.Balance(backends)
		if err != nil {
			t.Fatalf("Balance() returned an error: %v", err)
		}

		expectedBackend := backends[idx%amountBackends]
		if res != expectedBackend {
			t.Errorf("Expected backend %s, got %s", expectedBackend.URL, res.URL)
		}
	}

}

func TestRoundRobinSkipsUnhealthy(t *testing.T) {
	amountBackends := 3
	backends := createBackends(t, amountBackends)
	rr := &RoundRobin{}

	unhealthyBackendIdx := 1
	backends[unhealthyBackendIdx].SetAlive(false)

	totalRounds := 2 * amountBackends
	for range totalRounds {
		res, err := rr.Balance(backends)
		if err != nil {
			t.Errorf("Balance() returned an error: %v", err)
		}

		unhealthyBackend := backends[unhealthyBackendIdx]
		if res == unhealthyBackend {
			t.Error("Round robin chose unhealthy backend")
		}
	}
}

func TestRoundRobinNoHealthyBackends(t *testing.T) {
	amountBackends := 3
	unhealthyBackends := createBackends(t, amountBackends)
	rr := &RoundRobin{}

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
			res, err := rr.Balance(tc.backends)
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

func TestRoundRobinConcurrent(t *testing.T) {
	amountBackends := 3
	backends := createBackends(t, amountBackends)
	rr := &RoundRobin{}

	hits := make([]atomic.Int64, amountBackends)
	indexes := make(map[*Backend]int)

	for idx := range amountBackends {
		indexes[backends[idx]] = idx
	}

	var wg sync.WaitGroup

	const goroutines = 100
	const iterations = 9

	wg.Add(goroutines)
	for range goroutines {
		go func() {
			defer wg.Done()
			for range iterations {
				res, err := rr.Balance(backends)
				if err != nil {
					t.Errorf("Balance() returned an error: %v", err)
				}
				idx := indexes[res]
				hits[idx].Add(1)
			}
		}()
	}

	wg.Wait()

	expected := goroutines * iterations / amountBackends
	for idx := range hits {
		hit := int(hits[idx].Load())
		if hit != expected {
			t.Errorf("Load was expected to be distributed equally, expected %d, got %d", expected, hit)
		}
	}
}
