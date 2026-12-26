package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"campaign-composer/internal/db"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/segment"
)

// CampaignStore is the data of the campaigns.
type CampaignStore interface {
	CreateCampaign(ctx context.Context, brief string) (db.Campaign, error)
	Campaign(ctx context.Context, id int64) (db.Campaign, error)
	Campaigns(ctx context.Context) ([]db.Campaign, error)
	CountRecipients(ctx context.Context, rule segment.Rule, now time.Time) (db.RecipientCounts, error)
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

const noCampaign = "Böyle bir kampanya yok."

// stateTexts is what the screen calls each state.
var stateTexts = map[string]string{
	"preparing":      "Hazırlanıyor",
	"interrupted":    "Yarıda kaldı",
	"ready":          "Hazır",
	"question":       "Soru var",
	"unsupported":    "Desteklenmiyor",
	"not_recognized": "Anlaşılamadı",
	"failed":         "Hazırlanamadı",
}

// Routes registers the endpoints of the campaigns.
func (c *Campaigns) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/llm", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"mock": c.model.Mock, "examples": c.model.Examples})
	})
	mux.HandleFunc("POST /api/campaigns", c.create)
	mux.HandleFunc("GET /api/campaigns", c.list)
	mux.HandleFunc("GET /api/campaigns/{id}", c.withCampaign(c.one))
	mux.HandleFunc("GET /api/campaigns/{id}/recipients", c.withCampaign(c.recipients))
	mux.HandleFunc("POST /api/campaigns/{id}/segment", c.retry)
}

type campaignView struct {
	ID         int64          `json:"id"`
	Brief      string         `json:"brief"`
	State      string         `json:"state"`
	StateText  string         `json:"state_text"`
	Message    string         `json:"message"`
	CanRetry   bool           `json:"can_retry"`
	CreatedAt  time.Time      `json:"created_at"`
	Conditions *conditionView `json:"conditions,omitempty"`
}

type conditionView struct {
	Text     string          `json:"text"`
	Children []conditionView `json:"children,omitempty"`
}

func conditions(d segment.Description) conditionView {
	view := conditionView{Text: d.Text}
	for _, child := range d.Children {
		view.Children = append(view.Children, conditions(child))
	}
	return view
}

func view(c db.Campaign) campaignView {
	state := string(c.State)
	if c.Interrupted {
		state = "interrupted"
	}
	v := campaignView{
		ID: c.ID, Brief: c.Brief, State: state, StateText: stateTexts[state], CreatedAt: c.CreatedAt,
		CanRetry: state != "preparing" && state != "ready",
	}
	switch state {
	case "question", "unsupported":
		v.Message = c.Message
	case "not_recognized":
		v.Message = "Mock LLM bu brief'i anlayamadı."
	case "failed":
		v.Message = "Segment hazırlanamadı."
	case "interrupted":
		v.Message = "Hazırlık yarıda kaldı."
	}
	if _, ok := c.Rule.Root(); ok {
		described := conditions(c.Rule.Describe())
		v.Conditions = &described
	}
	return v
}

// detached is a context for writes that must happen although the browser may
// have left.
func detached(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(r.Context()), queryTimeout)
}

func (c *Campaigns) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Brief string `json:"brief"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "İstek okunamadı.")
		return
	}
	ctx, cancel := detached(r)
	defer cancel()
	campaign, err := c.store.CreateCampaign(ctx, body.Brief)
	if err != nil {
		log.Print(err)
		writeError(w, http.StatusInternalServerError, "Kampanya kaydedilemedi.")
		return
	}
	c.prepare(campaign)
	writeJSON(w, http.StatusCreated, map[string]int64{"id": campaign.ID})
}

// id reads the campaign number of the path, answering 404 if it is none.
func id(w http.ResponseWriter, r *http.Request) (int64, bool) {
	n, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, noCampaign)
	}
	return n, err == nil
}

func (c *Campaigns) retry(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	ctx, cancel := detached(r)
	defer cancel()
	campaign, err := c.store.ClaimAttempt(ctx, n)
	switch {
	case errors.Is(err, db.ErrNoCampaign):
		writeError(w, http.StatusNotFound, noCampaign)
	case errors.Is(err, db.ErrNotRetryable):
		writeError(w, http.StatusConflict, "Bu kampanya şu anda yeniden denenemez.")
	case err != nil:
		log.Print(err)
		writeError(w, http.StatusInternalServerError, "Kampanya yeniden denenemedi.")
	default:
		c.prepare(campaign)
		writeJSON(w, http.StatusAccepted, map[string]int64{"id": campaign.ID})
	}
}

func (c *Campaigns) list(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	campaigns, err := c.store.Campaigns(ctx)
	if err != nil {
		log.Print(err)
		writeError(w, http.StatusInternalServerError, "Kampanyalar okunamadı.")
		return
	}
	views := make([]campaignView, len(campaigns))
	for i, campaign := range campaigns {
		views[i] = view(campaign)
	}
	writeJSON(w, http.StatusOK, map[string]any{"campaigns": views})
}

// withCampaign reads the campaign of the path before handle.
func (c *Campaigns) withCampaign(handle func(http.ResponseWriter, *http.Request, db.Campaign)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		n, ok := id(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()
		campaign, err := c.store.Campaign(ctx, n)
		switch {
		case errors.Is(err, db.ErrNoCampaign):
			writeError(w, http.StatusNotFound, noCampaign)
		case errors.Is(err, db.ErrDamagedRule):
			log.Print(err)
			writeError(w, http.StatusInternalServerError, "Kampanyanın kayıtlı segmenti okunamadı.")
		case err != nil:
			log.Print(err)
			writeError(w, http.StatusInternalServerError, "Kampanya okunamadı.")
		default:
			handle(w, r, campaign)
		}
	}
}

func (c *Campaigns) one(w http.ResponseWriter, _ *http.Request, campaign db.Campaign) {
	writeJSON(w, http.StatusOK, view(campaign))
}

type channelView struct {
	SMS   int `json:"sms"`
	Email int `json:"email"`
	Total int `json:"total"`
}

type recipientsView struct {
	Selected  channelView `json:"selected"`
	Reachable channelView `json:"reachable"`
	Everyone  bool        `json:"everyone"`
}

// recipients counts the people of a campaign now. The count is for the screen
// only: nothing of it goes to the LLM.
func (c *Campaigns) recipients(w http.ResponseWriter, r *http.Request, campaign db.Campaign) {
	if campaign.State != db.Ready {
		writeError(w, http.StatusConflict, "Kampanyanın segmenti henüz hazır değil.")
		return
	}
	counts, err := c.store.CountRecipients(r.Context(), campaign.Rule, time.Now())
	if err != nil {
		log.Print(err)
		writeError(w, http.StatusInternalServerError, "Kişi sayısı hesaplanamadı.")
		return
	}
	writeJSON(w, http.StatusOK, recipientsView{
		Selected: channelView(counts.Selected), Reachable: channelView(counts.Reachable), Everyone: counts.Everyone,
	})
}
