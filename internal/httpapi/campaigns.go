package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/segment"
	"campaign-composer/internal/visible"
)

// CampaignStore is the data of the campaigns.
type CampaignStore interface {
	CreateCampaignOnce(ctx context.Context, brief, key string) (db.Campaign, bool, error)
	CampaignOfKey(ctx context.Context, brief, key string) (db.Campaign, error)
	Campaign(ctx context.Context, id int64) (db.Campaign, error)
	Campaigns(ctx context.Context) ([]db.Campaign, error)
	CountRecipients(ctx context.Context, rule segment.Rule, now time.Time) (db.RecipientCounts, error)
	ClaimAttempt(ctx context.Context, id int64) (db.Campaign, error)
	CheckAttempt(ctx context.Context, id int64) error
	FinishAttempt(ctx context.Context, id int64, attempt int, o db.Outcome) error
	EndAttempt(ctx context.Context, id int64, attempt int) error
	AnswerQuestions(ctx context.Context, id int64, round int, answers []db.Answer) (db.Campaign, bool, error)
	CheckAnswers(ctx context.Context, id int64, round int, answers []db.Answer) (db.Campaign, bool, error)
	ClaimContent(ctx context.Context, id int64, version int) (db.Campaign, error)
	CheckContent(ctx context.Context, id int64, version int) error
	FinishContent(ctx context.Context, id int64, attempt int, t content.Texts, problem string) error
	EndContent(ctx context.Context, id int64, attempt int) error
	SetChannels(ctx context.Context, id int64, version int, on content.Channels) (db.Campaign, error)
	SetTexts(ctx context.Context, id int64, version int, t content.Texts) (db.Campaign, error)
	Preview(ctx context.Context, id int64, now time.Time) (db.Preview, error)
	Approve(ctx context.Context, id int64, a db.Approval, now time.Time) (db.Receipt, error)
	Stop(ctx context.Context, campaign int64) (db.Progress, error)
	RecordCall(ctx context.Context, c db.Call) error
}

// LLM is the model that prepares segments, and what the screen says about it.
type LLM struct {
	Client   llm.Client
	Name     string // of the model, for the records
	Mock     bool
	Examples []string // briefs it is known to understand
	AtOnce   int      // pieces of work that may call it at once; 0: 5
}

const noCampaign = "Böyle bir kampanya yok."

// Limits of what a marketer may send.
const (
	maxBody  = 16 << 10 // bytes
	maxTexts = 64 << 10 // bytes: three texts of 4,000 letters do not fit maxBody
	maxBrief = 2000     // characters
)

// stateTexts is what the screen calls each state.
var stateTexts = map[string]string{
	"preparing":      "Hazırlanıyor",
	"interrupted":    "Yarıda kaldı",
	"ready":          "Hazır",
	"question":       "Soru var",
	"unsupported":    "Desteklenmiyor",
	"not_recognized": "Anlaşılamadı",
	"failed":         "Hazırlanamadı",
	"rewrite":        "Brief yeniden yazılmalı",
}

// sendTexts is what the screen calls a campaign once it is approved.
var sendTexts = map[db.SendState]string{
	db.SendRunning:   "Gönderiliyor",
	db.SendStopping:  "Durduruluyor",
	db.SendStopped:   "Durduruldu",
	db.SendCompleted: "Tamamlandı",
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
	mux.HandleFunc("POST /api/campaigns/{id}/answers", c.answer)
	mux.HandleFunc("POST /api/campaigns/{id}/content", c.produceAgain)
	mux.HandleFunc("GET /api/campaigns/{id}/content", c.stream)
	mux.HandleFunc("PUT /api/campaigns/{id}/channels", c.setChannels)
	mux.HandleFunc("PUT /api/campaigns/{id}/texts", c.setTexts)
	mux.HandleFunc("GET /api/campaigns/{id}/approval", c.preview)
	mux.HandleFunc("POST /api/campaigns/{id}/approval", c.approve)
	mux.HandleFunc("POST /api/campaigns/{id}/stop", c.stop)
	mux.HandleFunc("GET /api/campaigns/{id}/progress", c.watch)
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
	Questions  *questionsView `json:"questions,omitempty"` // of the open round
	Answered   []answeredView `json:"answered,omitempty"`
	*readyView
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
		CanRetry: state != "preparing" && state != "ready" && state != "rewrite" && openRound(c) == nil,
	}
	if c.SendState != "" {
		v.StateText = sendTexts[c.SendState]
	}
	switch state {
	case "unsupported":
		v.Message = c.Message
	case "rewrite":
		v.Message = "İki tur sorudan sonra da brief netleşmedi. Brief'i yeniden yazın."
	case "not_recognized":
		v.Message = "Mock LLM bu brief'i anlayamadı."
		if c.Message != "" { // the word that stopped it
			v.Message = "Mock LLM “" + c.Message + "” sözcüğünü anlayamadı."
		}
	case "failed":
		v.Message = "Segment hazırlanamadı." + callFailures[llm.ErrorKind(c.Message)]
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

// readJSON reads the body of a request into into, strictly. If it cannot be
// taken, it returns the status and what the screen says.
func readJSON(w http.ResponseWriter, r *http.Request, into any) (status int, message string) {
	return readUpTo(w, r, maxBody, into)
}

// readUpTo is readJSON with a limit of its own.
func readUpTo(w http.ResponseWriter, r *http.Request, limit int64, into any) (status int, message string) {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	d.DisallowUnknownFields()
	err := d.Decode(into)
	if err == nil {
		// Read to the end, so that a longer body is seen.
		if _, err = d.Token(); err == io.EOF {
			err = nil
		} else if err == nil {
			err = errors.New("something follows the body")
		}
	}
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return http.StatusRequestEntityTooLarge, "İstek çok büyük."
	case err != nil:
		return http.StatusBadRequest, unreadable
	}
	return 0, ""
}

const unreadable = "İstek okunamadı."

// readBrief reads and checks the brief of a request. If it cannot be taken, it
// returns the status and what the screen says. No key and no card number of it
// goes further than here.
func readBrief(w http.ResponseWriter, r *http.Request) (brief string, status int, message string) {
	var body struct {
		Brief string `json:"brief"`
	}
	status, message = readJSON(w, r, &body)
	switch {
	case message != "":
		return "", status, message
	// The decoder writes U+FFFD for invalid UTF-8 and a lone surrogate. One sent
	// as such stands for text that broke earlier.
	case strings.ContainsAny(body.Brief, "\x00\ufffd"):
		return "", http.StatusBadRequest, "Brief geçersiz bir karakter içeriyor."
	// Every call of the LLM costs money, so it gets nothing that reads as empty.
	case !visible.Any(body.Brief):
		return "", http.StatusBadRequest, "Brief boş olamaz."
	case utf8.RuneCountInString(body.Brief) > maxBrief:
		return "", http.StatusBadRequest, "Brief en fazla 2.000 karakter olabilir."
	}
	return masked(body.Brief), 0, ""
}

func (c *Campaigns) create(w http.ResponseWriter, r *http.Request) {
	brief, status, message := readBrief(w, r)
	if message != "" {
		writeError(w, status, message)
		return
	}
	key, ok := requestKey(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "İstek anahtarı geçersiz.")
		return
	}
	ctx, cancel := detached(r)
	defer cancel()
	var campaign db.Campaign
	var created bool
	var err error
	noPlace := c.inPlace(ctx, func() *job {
		campaign, created, err = c.store.CreateCampaignOnce(ctx, brief, key)
		if err != nil || !created {
			return nil
		}
		return c.preparation(campaign)
	})
	// Without a place, a brief that is stored already still gets its answer.
	if noPlace != nil {
		if err, ok = unplaced(w, noPlace, func() (err error) {
			if key == "" {
				return errFull
			}
			if campaign, err = c.store.CampaignOfKey(ctx, brief, key); errors.Is(err, db.ErrNoCampaign) {
				return errFull
			}
			return err
		}); !ok {
			return
		}
	}
	switch {
	case errors.Is(err, errFull):
		writeError(w, http.StatusTooManyRequests, busyBrief)
	case errors.Is(err, db.ErrKeyReused):
		writeError(w, http.StatusConflict, "Bu istek anahtarı başka bir brief için kullanılmış.")
	case err != nil:
		log.Print(err)
		writeError(w, http.StatusInternalServerError, "Kampanyanın kaydedilip kaydedilmediği bilinmiyor; listeye bakın.")
	case !created:
		writeJSON(w, http.StatusOK, map[string]int64{"id": campaign.ID})
	default:
		writeJSON(w, http.StatusCreated, map[string]int64{"id": campaign.ID})
	}
}

// requestKey reads the header Idempotency-Key: empty without one, and not ok
// unless it is a single UUID.
func requestKey(r *http.Request) (key string, ok bool) {
	values := r.Header.Values("Idempotency-Key")
	if len(values) == 0 {
		return "", true
	}
	if len(values) > 1 || !isUUID(values[0]) {
		return "", false
	}
	return values[0], true
}

// isUUID reports whether s is written as 8-4-4-4-12 hexadecimal digits.
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := range len(s) {
		switch i {
		case 8, 13, 18, 23:
			if s[i] != '-' {
				return false
			}
		default:
			if !strings.ContainsRune("0123456789abcdefABCDEF", rune(s[i])) {
				return false
			}
		}
	}
	return true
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
	var campaign db.Campaign
	var err error
	noPlace := c.inPlace(ctx, func() *job {
		if campaign, err = c.store.ClaimAttempt(ctx, n); err != nil {
			return nil
		}
		return c.preparation(campaign)
	})
	// Without a place, a request that would start nothing still hears why.
	if noPlace != nil {
		if err, ok = unplaced(w, noPlace, func() error {
			if err := c.store.CheckAttempt(ctx, n); err != nil {
				return err
			}
			return errFull
		}); !ok {
			return
		}
	}
	switch {
	case errors.Is(err, errFull):
		writeError(w, http.StatusTooManyRequests, busyRetry)
	case errors.Is(err, db.ErrNoCampaign):
		writeError(w, http.StatusNotFound, noCampaign)
	case errors.Is(err, db.ErrNotRetryable):
		writeError(w, http.StatusConflict, "Bu kampanya şu anda yeniden denenemez.")
	case err != nil:
		log.Print(err)
		writeError(w, http.StatusInternalServerError, "Yeni denemenin başlayıp başlamadığı bilinmiyor; kampanyanın durumuna bakın.")
	default:
		writeJSON(w, http.StatusAccepted, map[string]int64{"id": campaign.ID})
	}
}

// listedView is a campaign in the list, which has no counts of its messages.
type listedView struct {
	campaignView
	Sending bool `json:"sending,omitempty"` // not every message is final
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
	views := make([]listedView, len(campaigns))
	for i, campaign := range campaigns {
		sending := campaign.SendState == db.SendRunning || campaign.SendState == db.SendStopping
		views[i] = listedView{view(campaign), sending}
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
	writeJSON(w, http.StatusOK, fullView(campaign))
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
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	counts, err := c.store.CountRecipients(ctx, campaign.Rule, time.Now())
	if err != nil {
		log.Print(err)
		writeError(w, http.StatusInternalServerError, "Kişi sayısı hesaplanamadı.")
		return
	}
	writeJSON(w, http.StatusOK, recipientsOf(counts))
}
