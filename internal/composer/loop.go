package composer

import (
	"context"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/segment"
)

// The tools of the segment stage. None of them creates or sends a campaign.
const (
	ProposeSegment    = "propose_segment"
	AskClarification  = "ask_clarification"
	ReportUnsupported = "report_unsupported"
)

// Kind is how a brief ended up.
type Kind string

const (
	Rule        Kind = "rule"
	Question    Kind = "question"
	Unsupported Kind = "unsupported"
)

// Result is what a brief became: a rule, a question to the marketer or the
// reason why it cannot be served.
type Result struct {
	Kind Kind
	Rule segment.Rule
	Text string
}

// Compose asks client for the segment of brief, written on the day today.
func Compose(ctx context.Context, client llm.Client, brief string, today calendar.Date) (Result, error) {
	return Result{}, nil
}
