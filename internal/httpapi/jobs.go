package httpapi

// This file prepares segments and their content in the background. Each attempt
// works for at most workLimit, and the database ends it a little later, so that
// two attempts of a campaign never run at once.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"runtime"
	"runtime/debug"
	"sync"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/composer"
	"campaign-composer/internal/db"
	"campaign-composer/internal/llm"
)

const (
	workLimit  = 60 * time.Second
	writeLimit = 5 * time.Second
)

// Campaigns serves the campaigns and prepares them in the background.
type Campaigns struct {
	store CampaignStore
	model LLM

	ctx    context.Context // ends when Stop is called
	cancel context.CancelFunc
	wg     sync.WaitGroup
	mu     sync.Mutex // guards the start of a preparation against Stop
	places *places

	live liveTexts
}

// NewCampaigns returns the campaigns of store, prepared with model.
func NewCampaigns(store CampaignStore, model LLM) *Campaigns {
	ctx, cancel := context.WithCancel(context.Background())
	return &Campaigns{store: store, model: model, ctx: ctx, cancel: cancel,
		places: newPlaces(model.AtOnce), live: newLiveTexts()}
}

// Stop cancels the preparations that are running, ends their attempts and waits
// for them.
func (c *Campaigns) Stop() {
	c.mu.Lock()
	c.cancel()
	c.mu.Unlock()
	c.wg.Wait()
}

// background runs work, or stopped if the process is stopping.
func (c *Campaigns) background(work, stopped func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ctx.Err() != nil {
		stopped()
		return
	}
	c.wg.Go(work)
}

func (c *Campaigns) attempt(campaign db.Campaign) {
	ctx, cancel := context.WithTimeout(c.ctx, workLimit)
	defer cancel()
	result, err := c.compose(ctx, campaign)
	if err != nil && c.ctx.Err() != nil {
		c.end(campaign)
		return
	}
	outcome := db.Outcome{State: db.State(result.Kind), Rule: result.Rule, Message: result.Text}
	var unknown llm.NotRecognized
	switch {
	case errors.As(err, &unknown):
		outcome = db.Outcome{State: db.NotRecognized, Message: unknown.Word}
	case errors.Is(err, llm.ErrNotRecognized):
		outcome = db.Outcome{State: db.NotRecognized}
	case err != nil:
		log.Printf("campaign %d: %v", campaign.ID, err)
		outcome = db.Outcome{State: db.Failed, Message: string(failureKind(err))}
	case result.Kind == composer.Rule:
		outcome.State = db.Ready
		outcome.Channels, outcome.Turkish, outcome.Tone = result.Channels, result.Turkish, result.Tone
	case result.Kind == composer.Question:
		outcome.Message, outcome.Questions = "", asked(result.Questions)
	}
	stored := c.write(campaign, func(ctx context.Context) error {
		return c.store.FinishAttempt(ctx, campaign.ID, campaign.Attempt, outcome)
	})
	if stored && outcome.State == db.Ready {
		c.firstContent(campaign)
	}
}

// compose is composer.Compose that turns a panic into an error, so that a fault
// in the background does not stop the process.
func (c *Campaigns) compose(ctx context.Context, campaign db.Campaign) (result composer.Result, err error) {
	defer func() {
		if p := recover(); p != nil {
			logPanic("preparing", p)
			err = fmt.Errorf("panic while preparing")
		}
	}()
	return composer.Compose(ctx, c.recording(campaign.ID, db.ForSegment, campaign.Attempt), campaign.Brief, calendar.Today(time.Now()),
		answersOf(campaign.Rounds)...)
}

// logPanic logs where a panic was. Its value may quote the request, so only an error
// of Go itself is written out.
func logPanic(while string, value any) {
	what := fmt.Sprintf("a value of type %T", value)
	if e, ok := value.(runtime.Error); ok {
		what = e.Error()
	}
	log.Printf("panic while %s: %s\n%s", while, what, debug.Stack())
}

// end ends an attempt that was cut off, so that it can be tried again at once.
func (c *Campaigns) end(campaign db.Campaign) {
	c.write(campaign, func(ctx context.Context) error {
		return c.store.EndAttempt(ctx, campaign.ID, campaign.Attempt)
	})
}

// write stores something of an attempt, also while the process is stopping.
func (c *Campaigns) write(campaign db.Campaign, store func(context.Context) error) (stored bool) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.ctx), writeLimit)
	defer cancel()
	// The error names no brief: the queries do not quote their parameters.
	err := store(ctx)
	if err != nil {
		log.Printf("campaign %d: %v", campaign.ID, err)
	}
	return err == nil
}
