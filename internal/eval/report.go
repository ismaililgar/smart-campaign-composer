package eval

import "time"

// About is what a report says of its run.
type About struct {
	Mock    bool
	Start   time.Time
	Earlier float64 // dollars spent before
}

// Report writes the result as Markdown.
func Report(a About, m *Meter, outcomes []Outcome) string { return "" }
