package downloader

import "golang.org/x/time/rate"

// newLimiter builds a token-bucket limiter at rps requests/second with a small
// burst so short bursts of concurrent workers don't stall on each other.
func newLimiter(rps float64) *rate.Limiter {
	if rps <= 0 {
		rps = 1
	}
	burst := int(rps)
	if burst < 1 {
		burst = 1
	}
	return rate.NewLimiter(rate.Limit(rps), burst)
}
