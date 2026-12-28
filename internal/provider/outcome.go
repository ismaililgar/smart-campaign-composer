package provider

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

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

// DefaultDelay and the rates below are the defaults of DECISIONS.md.
const DefaultDelay = 2 * time.Second

var defaultRates = Rates{Temporary: 5, Permanent: 1, Delayed: 3, Dropped: 1, RateLimited: 0.2}

// Pick returns the outcome of a draw from 0 up to 100. Each outcome has its own
// part of that range, as wide as its rate.
func (r Rates) Pick(draw float64) Outcome {
	for _, part := range []struct {
		outcome Outcome
		rate    float64
	}{
		{Temporary, r.Temporary}, {Permanent, r.Permanent}, {Delayed, r.Delayed},
		{Dropped, r.Dropped}, {RateLimited, r.RateLimited},
	} {
		if draw < part.rate {
			return part.outcome
		}
		draw -= part.rate
	}
	return Normal
}

// ReadOptions reads the behavior of the provider from its environment. A
// variable that is not set or empty keeps its default. An error starts with the
// name of the variable.
func ReadOptions(getenv func(string) string) (Options, error) {
	options := Options{Rates: defaultRates, Delay: DefaultDelay}
	variables := []struct {
		name string
		rate *float64
	}{
		{"PROVIDER_TEMPORARY_ERROR_PERCENT", &options.Rates.Temporary},
		{"PROVIDER_PERMANENT_ERROR_PERCENT", &options.Rates.Permanent},
		{"PROVIDER_DELAY_PERCENT", &options.Rates.Delayed},
		{"PROVIDER_DROPPED_PERCENT", &options.Rates.Dropped},
		{"PROVIDER_RATE_LIMIT_PERCENT", &options.Rates.RateLimited},
	}
	sum := 0.0
	var names []string
	for _, v := range variables {
		if text := getenv(v.name); text != "" {
			rate, err := strconv.ParseFloat(text, 64)
			// Written so that NaN, which no comparison holds for, is refused.
			if err != nil || !(rate >= 0 && rate <= 100) {
				return Options{}, fmt.Errorf("%s must be a number from 0 to 100", v.name)
			}
			*v.rate = rate
		}
		sum += *v.rate
		names = append(names, v.name)
	}
	// The margin is for binary floating point: 19.7+26.3+6.7+26.6+20.7 comes to
	// a little more than 100.
	if sum > 100+1e-9 {
		return Options{}, fmt.Errorf("%s: together they are %g percent, more than 100",
			strings.Join(names, ", "), sum)
	}
	if text := getenv("PROVIDER_DELAY"); text != "" {
		delay, err := time.ParseDuration(text)
		if err != nil || delay < 0 {
			return Options{}, fmt.Errorf(`PROVIDER_DELAY must be a time such as "2s"`)
		}
		options.Delay = delay
	}
	return options, nil
}
