package httpapi

import (
	"context"
	"net/http"

	"campaign-composer/internal/db"
	"campaign-composer/internal/llm"
)

// CampaignStore is the data of the campaigns.
type CampaignStore interface {
	CreateCampaign(ctx context.Context, brief string) (db.Campaign, error)
	Campaign(ctx context.Context, id int64) (db.Campaign, error)
	Campaigns(ctx context.Context) ([]db.Campaign, error)
	ClaimAttempt(ctx context.Context, id int64) (db.Campaign, error)
	FinishAttempt(ctx context.Context, id int64, attempt int, o db.Outcome) error
	EndAttempt(ctx context.Context, id int64, attempt int) error
}

// LLM is the model that prepares segments, and what the screen says about it.
type LLM struct {
	Client   llm.Client
	Mock     bool
	Examples []string // briefs it is known to understand
}

// Campaigns serves the campaigns and prepares their segments in the background.
type Campaigns struct{}

// NewCampaigns returns the campaigns of store, prepared with model.
func NewCampaigns(store CampaignStore, model LLM) *Campaigns {
	return &Campaigns{}
}

// Routes registers the endpoints of the campaigns.
func (c *Campaigns) Routes(mux *http.ServeMux) {}

// Stop cancels the preparations that are running and waits for them.
func (c *Campaigns) Stop() {}
