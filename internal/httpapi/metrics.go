package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"maps"
	"net/http"
	"slices"

	"campaign-composer/internal/db"
)

// TotalsStore is the data of /metrics.
type TotalsStore interface {
	Totals(ctx context.Context) ([]db.ChannelTotals, error)
}

// Metrics registers /metrics, the totals of all workers in the text format of
// Prometheus. The labels are closed lists: nothing of a person or a campaign.
func Metrics(store TotalsStore) func(*http.ServeMux) {
	return func(mux *http.ServeMux) {
		mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
			defer cancel()
			totals, err := store.Totals(ctx)
			if err != nil {
				log.Print(err)
				http.Error(w, "the database cannot be read", http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
			if _, err := w.Write(metricsText(totals)); err != nil {
				log.Printf("write the metrics: %v", err)
			}
		})
	}
}

func metricsText(totals []db.ChannelTotals) []byte {
	var b bytes.Buffer
	metric := func(name, kind, help string, of func(db.ChannelTotals)) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, kind)
		for _, t := range totals {
			of(t)
		}
	}
	number := func(name string, value func(db.ChannelTotals) int) func(db.ChannelTotals) {
		return func(t db.ChannelTotals) { fmt.Fprintf(&b, "%s{channel=%q} %d\n", name, t.Channel, value(t)) }
	}
	metric("campaign_messages", "gauge", "Messages by channel and state.", func(t db.ChannelTotals) {
		for _, state := range slices.Sorted(maps.Keys(t.States)) {
			fmt.Fprintf(&b, "campaign_messages{channel=%q,state=%q} %d\n", t.Channel, state, t.States[state])
		}
	})
	metric("campaign_queue_length", "gauge", "Messages that are queued or being sent.",
		number("campaign_queue_length", func(t db.ChannelTotals) int { return t.Queue }))
	metric("campaign_send_retries_total", "counter", "Requests that sent a message to the provider again.",
		number("campaign_send_retries_total", func(t db.ChannelTotals) int { return t.Retries }))
	metric("campaign_rate_limited_total", "counter", "Answers 429 of the provider.",
		number("campaign_rate_limited_total", func(t db.ChannelTotals) int { return t.Limited }))
	return b.Bytes()
}
