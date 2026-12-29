package db

import (
	"context"

	"campaign-composer/internal/llm"
)

// Purpose is what a call of the LLM was for.
type Purpose string

const (
	ForSegment Purpose = "segment"
	ForContent Purpose = "content"
)

// Call is one call of the LLM: which attempt it belongs to, what it cost and how
// it ended.
type Call struct {
	Campaign int64
	Purpose  Purpose
	Attempt  int // of the segment or of the content
	Usage    llm.Usage
	Ended    CallEnd
}

// CallEnd is how a call ended: with an answer, with an error of that kind of
// llm.ErrorKind, or as below.
type CallEnd string

const (
	Answered         CallEnd = "answered"
	EndedByUs        CallEnd = "ended_by_us"        // too long an answer, or the process stops
	TimeOver         CallEnd = "time_over"          // of the attempt
	BriefNotReadable CallEnd = "brief_not_readable" // by the mock
)

// RecordCall stores a call.
func (s *Store) RecordCall(context.Context, Call) error { return nil }
