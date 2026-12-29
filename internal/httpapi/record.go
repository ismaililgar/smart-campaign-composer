package httpapi

// This file records what each call of the LLM cost.

import (
	"context"
	"errors"
	"log"
	"time"

	"campaign-composer/internal/db"
	"campaign-composer/internal/llm"
)

// recordLimit is short: the work, one record and the result have to fit into the
// 70 s of an attempt.
const recordLimit = 2 * time.Second

// recorder is the model for one attempt. A record that fails is logged and
// changes nothing else.
type recorder struct {
	llm.Client
	store CampaignStore
	call  db.Call // without its cost and its end
}

func (c *Campaigns) recording(campaign int64, purpose db.Purpose, attempt int) llm.Client {
	return recorder{c.model.Client, c.store, db.Call{Campaign: campaign, Purpose: purpose, Attempt: attempt}}
}

func (r recorder) Respond(ctx context.Context, request llm.Request) (response llm.Response, err error) {
	call := r.call
	call.Ended = db.CallEnd(llm.Broken) // if the client panics
	// Deferred, and also when the attempt is over: the call has cost what it has.
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordLimit)
		defer cancel()
		if err := r.store.RecordCall(ctx, call); err != nil {
			log.Print(err)
		}
	}()
	response, err = r.Client.Respond(ctx, request)
	call.Usage, call.Ended = response.Usage, endOf(err)
	var failed *llm.CallError
	if errors.As(err, &failed) {
		call.Usage = failed.Usage
	}
	return response, err
}

func endOf(err error) db.CallEnd {
	var failed *llm.CallError
	switch {
	case err == nil:
		return db.Answered
	case errors.Is(err, context.DeadlineExceeded):
		return db.TimeOver
	case errors.Is(err, context.Canceled):
		return db.EndedByUs
	case errors.Is(err, llm.ErrNotRecognized):
		return db.BriefNotReadable
	case errors.As(err, &failed):
		return db.CallEnd(failed.Kind)
	}
	return db.CallEnd(llm.Broken)
}
