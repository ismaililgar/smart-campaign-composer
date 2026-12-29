package db

import (
	"context"
	"fmt"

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

// RecordCall stores a call of Model.
func (s *Store) RecordCall(ctx context.Context, c Call) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO llm_calls (campaign_id, purpose, attempt, model,
			input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, ended)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, c.Campaign, c.Purpose, c.Attempt, s.Model,
		c.Usage.Input, c.Usage.Output, c.Usage.CacheRead, c.Usage.CacheWrite, c.Ended)
	if err != nil {
		return fmt.Errorf("record a call for campaign %d: %w", c.Campaign, err)
	}
	return nil
}
