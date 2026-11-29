package model

import "testing"

func TestCanTransition(t *testing.T) {
	allowed := map[[2]Status]bool{
		{StatusPending, StatusReserved}:  true,
		{StatusPending, StatusFailed}:    true,
		{StatusReserved, StatusPaid}:     true,
		{StatusReserved, StatusFailed}:   true,
		{StatusReserved, StatusExpired}:  true,
	}
	all := []Status{StatusPending, StatusReserved, StatusPaid, StatusExpired, StatusFailed}
	for _, from := range all {
		for _, to := range all {
			if got := CanTransition(from, to); got != allowed[[2]Status{from, to}] {
				t.Errorf("%s -> %s: got %v", from, to, got)
			}
		}
	}
}
