package httpapi

// This file serves the approval of a campaign: what it would do, and doing it.

import (
	"context"
	"net/http"
	"time"

	"campaign-composer/internal/db"
)

type previewView struct {
	recipientsView
	List    string         `json:"list"`
	TooLong map[string]int `json:"too_long"`
	Repeats []repeatView   `json:"repeats"`
	Samples []sampleView   `json:"samples"`
}

type sampleView struct {
	Name    string `json:"name"`
	SMS     string `json:"sms"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

type repeatView struct {
	ID         int64     `json:"id"`
	ApprovedAt time.Time `json:"approved_at"`
	SameBrief  bool      `json:"same_brief"`
	SameRule   bool      `json:"same_rule"`
}

// recipientsOf is how the screen gets the counts.
func recipientsOf(c db.RecipientCounts) recipientsView {
	return recipientsView{
		Selected: channelView(c.Selected), Reachable: channelView(c.Reachable), Everyone: c.Everyone,
	}
}

func (c *Campaigns) preview(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	preview, err := c.store.Preview(ctx, n, time.Now())
	if err != nil {
		refused(w, err, "Onay bilgisi hazırlanamadı.")
		return
	}
	v := previewView{
		recipientsView: recipientsOf(preview.RecipientCounts),
		List:           preview.List, TooLong: preview.TooLong, Repeats: make([]repeatView, len(preview.Repeats)),
		Samples: make([]sampleView, len(preview.Samples)),
	}
	for i, repeat := range preview.Repeats {
		v.Repeats[i] = repeatView(repeat)
	}
	for i, sample := range preview.Samples {
		v.Samples[i] = sampleView(sample)
	}
	writeJSON(w, http.StatusOK, v)
}

func (c *Campaigns) approve(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	var body struct {
		Version int     `json:"version"`
		List    string  `json:"list"`
		Repeats []int64 `json:"repeats"`
	}
	if !versionBody(w, r, &body, func() int {
		if body.List == "" || body.Repeats == nil {
			return 0
		}
		return body.Version
	}) {
		return
	}
	// The browser may leave; what it asked for is done or not as a whole.
	ctx, cancel := detached(r)
	defer cancel()
	receipt, err := c.store.Approve(ctx, n,
		db.Approval{Version: body.Version, List: body.List, Repeats: body.Repeats}, time.Now())
	if err != nil {
		refused(w, err, "Kampanyanın onaylanıp onaylanmadığı bilinmiyor; kampanyanın durumuna bakın.")
		return
	}
	writeJSON(w, http.StatusOK, receiptView(receipt))
}
