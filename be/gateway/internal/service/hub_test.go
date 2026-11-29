package service

import "testing"

func TestHubNotify(t *testing.T) {
	h := NewHub()
	a, cancelA := h.Subscribe("o1")
	b, cancelB := h.Subscribe("o2")
	defer cancelB()

	h.Notify("o1")
	h.Notify("o1") // coalesces into the pending tick, never blocks
	select {
	case <-a:
	default:
		t.Fatal("subscriber of o1 not notified")
	}
	select {
	case <-b:
		t.Fatal("subscriber of o2 notified for o1")
	default:
	}

	cancelA()
	h.Notify("o1")
	if len(h.subs) != 1 {
		t.Fatalf("cancelled subscription not removed: %v", h.subs)
	}
}
