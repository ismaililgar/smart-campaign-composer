package provider

import "time"

// Outcome is what the provider does with a request that passed the limit.
type Outcome string

const (
	Normal      Outcome = ""             // store it and answer
	Temporary   Outcome = "temporary"    // 503, nothing stored
	Permanent   Outcome = "permanent"    // refused for good
	Delayed     Outcome = "delayed"      // stored, answered late
	Dropped     Outcome = "dropped"      // stored, never answered
	RateLimited Outcome = "rate_limited" // 429 although the limit has room
)

// Rates is how often each outcome is chosen, in percent of the requests.
type Rates struct {
	Temporary, Permanent, Delayed, Dropped, RateLimited float64
}

// Pick returns the outcome of a draw from 0 up to 100.
func (r Rates) Pick(draw float64) Outcome { return Normal }

// ReadOptions reads the behavior of the provider from its environment.
func ReadOptions(getenv func(string) string) (Options, error) {
	return Options{Delay: time.Duration(0)}, nil
}
