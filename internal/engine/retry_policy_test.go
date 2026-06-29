package engine

import (
	"testing"
	"time"
)

func TestCanRetry(t *testing.T) {
	cases := []struct {
		attempt     int
		maxAttempts int
		want        bool
	}{
		{1, 3, true},
		{2, 3, true},
		{3, 3, false},
		{4, 3, false},
		{1, 1, false},
		{0, 1, true},
	}
	for _, c := range cases {
		got := CanRetry(c.attempt, c.maxAttempts)
		if got != c.want {
			t.Errorf("CanRetry(%d, %d) = %v, want %v", c.attempt, c.maxAttempts, got, c.want)
		}
	}
}

func TestNextBackoff(t *testing.T) {
	if got := NextBackoff(5); got != 5*time.Second {
		t.Errorf("NextBackoff(5) = %v, want 5s", got)
	}
	if got := NextBackoff(0); got != 0 {
		t.Errorf("NextBackoff(0) = %v, want 0", got)
	}
}
