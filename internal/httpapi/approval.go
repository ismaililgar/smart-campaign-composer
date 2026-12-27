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
	}
	for i, repeat := range preview.Repeats {
		v.Repeats[i] = repeatView(repeat)
	}
	writeJSON(w, http.StatusOK, v)
}
