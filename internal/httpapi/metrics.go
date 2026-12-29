package httpapi

import (
	"context"
	"net/http"

	"campaign-composer/internal/db"
)

// TotalsStore is the data of /metrics.
type TotalsStore interface {
	Totals(ctx context.Context) ([]db.ChannelTotals, error)
}

// Metrics registers /metrics.
func Metrics(store TotalsStore) func(*http.ServeMux) {
	return func(*http.ServeMux) {}
}
