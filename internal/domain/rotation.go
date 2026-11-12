package domain

import "fmt"

// RotationStrategy picks which of a provider's keys serves the next request.
type RotationStrategy string

const (
	RotationRoundRobin RotationStrategy = "round_robin"
	RotationLeastUsed  RotationStrategy = "least_used"
	RotationFailover   RotationStrategy = "failover"
)

// ParseRotationStrategy converts stored text into a RotationStrategy.
func ParseRotationStrategy(s string) (RotationStrategy, error) {
	switch RotationStrategy(s) {
	case RotationRoundRobin, RotationLeastUsed, RotationFailover:
		return RotationStrategy(s), nil
	default:
		return "", fmt.Errorf("domain: unknown rotation strategy %q", s)
	}
}
