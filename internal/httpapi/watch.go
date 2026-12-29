package httpapi

// This file shows the sending of a campaign while it goes on.

import (
	"context"
	"log"
	"net/http"
	"time"

	"campaign-composer/internal/db"
)

const (
	// summaryEvery is the time between two summaries.
	summaryEvery = time.Second
	// summaryTimeout ends a read of the database that stands still. The page
	// takes 5 s without a summary for a lost connection.
	summaryTimeout = 4 * time.Second
)

// summaryEvent is all the page shows of the sending, so that a reader may miss
// events.
type summaryEvent struct {
	StateText string        `json:"state_text"`
	Progress  progressView  `json:"progress"`
	ByChannel byChannelView `json:"by_channel"`
}

// watch sends where the messages of an approved campaign stand, at once and then
// every second. Only after the last message is final it says "end"; a stream that
// ends without it was cut off, and the page asks again.
func (c *Campaigns) watch(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	campaign, err := c.summary(r.Context(), n)
	if err == nil && campaign.Progress == nil {
		writeError(w, http.StatusConflict, "Kampanya onaylanmadı; izlenecek bir gönderim yok.")
		return
	}
	if err != nil {
		refused(w, err, "Gönderimin durumu okunamadı.")
		return
	}
	send, done := c.live.events(w)
	defer done()
	next := time.NewTicker(summaryEvery)
	defer next.Stop()
	for {
		if !send("progress", summaryEvent{sendTexts[campaign.SendState],
			progressView(*campaign.Progress), byChannelOf(*campaign.ByChannel)}) {
			return
		}
		if campaign.Progress.Completed {
			send("end", struct{}{})
			return
		}
		select {
		case <-next.C:
		case <-r.Context().Done():
			return
		case <-c.live.ctx.Done():
			return
		}
		if campaign, err = c.summary(r.Context(), n); err != nil {
			if r.Context().Err() == nil {
				log.Print(err)
			}
			return
		}
	}
}

func (c *Campaigns) summary(ctx context.Context, id int64) (db.Campaign, error) {
	ctx, cancel := context.WithTimeout(ctx, summaryTimeout)
	defer cancel()
	return c.store.Campaign(ctx, id)
}
