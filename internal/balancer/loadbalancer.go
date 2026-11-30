package balancer

import (
	"errors"
)

var ErrNoHealthyBackends = errors.New("no healthy backends found")

// Strategy is an interface representing load balancing strategy.
type Strategy interface {
	// Balancing logic method for a given strategy.
	// Returns chosen backend and an error.
	Balance([]*Backend) (*Backend, error)
}

type LoadBalancer struct {
	// ...
}
