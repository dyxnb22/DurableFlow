package engine

import "time"

func CanRetry(attempt, maxAttempts int) bool {
	return attempt < maxAttempts
}

func NextBackoff(backoffSeconds int) time.Duration {
	return time.Duration(backoffSeconds) * time.Second
}
