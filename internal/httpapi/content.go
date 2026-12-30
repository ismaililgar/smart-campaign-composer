package httpapi

// This file serves the texts and channels of a campaign and produces the texts in
// the background.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
)

// readyView is what a campaign with a ready segment adds.
type readyView struct {
	Version int `json:"version"`
	// SegmentBy and Content.By are the LLM that made what is stored.
	SegmentBy string `json:"segment_by"`
	// Differences are the places where the brief and the rule may not agree.
	Differences []string      `json:"differences"`
	Channels    channelsView  `json:"channels"`
	Content     contentView   `json:"content"`
	Settings    []settingView `json:"settings"`
	Approved    *receiptView  `json:"approved,omitempty"`
	Progress    *progressView `json:"progress,omitempty"`

	ByChannel *byChannelView `json:"by_channel,omitempty"`
}

type byChannelView struct {
	SMS   channelProgressView `json:"sms"`
	Email channelProgressView `json:"email"`
}

type channelProgressView struct {
	Queued    int     `json:"queued"`
	Sending   int     `json:"sending"`
	Sent      int     `json:"sent"`
	Failed    int     `json:"failed"`
	Skipped   int     `json:"skipped"`
	Uncertain int     `json:"uncertain"`
	Cancelled int     `json:"cancelled"`
	PerSecond float64 `json:"per_second"`
}

func byChannelOf(b db.ByChannel) byChannelView {
	return byChannelView{SMS: channelProgressView(b.SMS), Email: channelProgressView(b.Email)}
}

type progressView struct {
	Queued    int  `json:"queued"`
	Sending   int  `json:"sending"`
	Sent      int  `json:"sent"`
	Failed    int  `json:"failed"`
	Skipped   int  `json:"skipped"`
	Uncertain int  `json:"uncertain"`
	Completed bool `json:"completed"`
	Cancelled int  `json:"cancelled,omitempty"`
	Stopped   bool `json:"stopped,omitempty"`
	// Of Uncertain, those still being tried.
	UncertainOpen int `json:"uncertain_open,omitempty"`
}

type channelsView struct {
	SMS   bool `json:"sms"`
	Email bool `json:"email"`
}

type contentView struct {
	State    db.ContentState `json:"state"`
	Problem  string          `json:"problem"`
	SMS      string          `json:"sms"`
	Subject  string          `json:"subject"`
	Body     string          `json:"body"`
	Warnings []string        `json:"warnings"`
	Typed    bool            `json:"typed"` // by hand
	By       string          `json:"by"`
}

type receiptView struct {
	ApprovedAt time.Time `json:"approved_at"`
	SMS        int       `json:"sms"`
	Email      int       `json:"email"`
}

// fullView is view with the questions and answers, and of a ready campaign with
// the version, the channels, the settings and the content.
func fullView(c db.Campaign) campaignView {
	v := view(c)
	v.Questions, v.Answered = openRound(c), answeredOf(c.Rounds)
	if c.State != db.Ready {
		return v
	}
	v.readyView = &readyView{
		Version: c.Version, SegmentBy: c.SegmentBy, Differences: differencesOf(c), Channels: channelsView(c.Channels), Settings: settingsOf(c),
		Content: contentView{
			State: c.Content, Problem: c.ContentProblem,
			SMS: c.Texts.SMS, Subject: c.Texts.Subject, Body: c.Texts.Body, Warnings: []string{}, Typed: c.Typed, By: c.ContentBy,
		},
	}
	// A channel without a text has nothing to warn about.
	written := content.Channels{SMS: c.Channels.SMS && c.Texts.SMS != "", Email: c.Channels.Email && c.Texts.Body != ""}
	source := composer.Source(c.Brief, answersOf(c.Rounds)...)
	// What Check lets pass in a typed text is told, not refused.
	for _, p := range content.Check(c.Texts, written, source) {
		if s := sentence(p); onlyWarns[p.Code] && !slices.Contains(v.Content.Warnings, s) {
			v.Content.Warnings = append(v.Content.Warnings, s)
		}
	}
	for _, w := range content.Warnings(c.Texts, written, source, c.Rule) {
		v.Content.Warnings = append(v.Content.Warnings, sentence(w))
	}
	if c.Receipt != nil {
		approved := receiptView(*c.Receipt)
		v.Approved = &approved
	}
	if c.Progress != nil {
		progress := progressView(*c.Progress)
		v.Progress = &progress
	}
	if c.ByChannel != nil {
		by := byChannelOf(*c.ByChannel)
		v.ByChannel = &by
	}
	return v
}

// fieldNames is what the screen calls each field.
var fieldNames = map[string]string{"sms": "SMS", "subject": "E-posta konusu", "body": "E-posta metni"}

// sentences say a problem or a warning; %s is the piece of the text, and in that of
// "word" the second is the word of the brief.
var sentences = map[string]string{
	"json":      "Yanıt okunamadı.",
	"empty":     "Metin boş.",
	"size":      "Metin çok uzun.",
	"channel":   "Kapalı bir kanal için metin yazıldı.",
	"character": "Görünmeyen ya da izin verilmeyen bir karakter var.",
	"variable":  "Bilinmeyen değişken ya da fazladan süslü parantez: %s",
	"link":      "Brief'te olmayan bağlantı: %s",
	"code":      "Brief'te olmayan kod: %s",
	"number":    "Brief'te olmayan sayı: %s",
	"audience":  "%s brief'te yalnızca kitle koşulu olarak geçiyor; alıcı bunu bir söz sanabilir.",
	"promise":   "“%s” brief'te geçmiyor; bir söz veriyor olabilir.",
	"missing":   "Brief'teki %s bu metinde yok.",
	"word":      "%s için brief'te yalnızca “%s” sözcüğü var; orada bir sayı olmayabilir.",
}

// onlyWarns are the problems that a text typed by hand may have: the marketer may
// know what the brief does not say, and innocent words read as links and codes.
var onlyWarns = map[string]bool{"link": true, "code": true, "number": true}

func sentence(p content.Problem) string {
	text := sentences[p.Code]
	switch strings.Count(text, "%s") {
	case 1:
		text = fmt.Sprintf(text, p.Found)
	case 2:
		text = fmt.Sprintf(text, p.Found, p.Word)
	}
	if p.Field == "" {
		return text
	}
	return fieldNames[p.Field] + ": " + text
}

// contentProblem is what the screen says about a production that failed.
func contentProblem(err error) string {
	var invalid *composer.InvalidContent
	if !errors.As(err, &invalid) {
		return "İçerik hazırlanamadı." + callFailures[failureKind(err)]
	}
	all := []string{"Yazılan metin kurallara uymadı."}
	for _, p := range invalid.Problems {
		all = append(all, sentence(p))
	}
	return strings.Join(all, " ")
}

// firstContent produces the content of a campaign whose segment has just become
// ready, unless the process is stopping.
func (c *Campaigns) firstContent(campaign db.Campaign) {
	if c.ctx.Err() != nil {
		return
	}
	var claimed db.Campaign
	// The segment attempt leaves the version as it was. If something has changed
	// it since, the marketer was faster and nothing is started.
	ok := c.write(campaign, func(ctx context.Context) (err error) {
		claimed, err = c.store.ClaimContent(ctx, campaign.ID, campaign.Version)
		return err
	})
	if ok {
		c.produce(claimed)
	}
}

// produce writes the texts of the production that campaign has claimed.
func (c *Campaigns) produce(campaign db.Campaign) {
	ctx, cancel := context.WithTimeout(c.ctx, workLimit)
	defer cancel()
	// Deferred: the readers are told the end only after the result is stored.
	show, done := c.live.begin(campaign.ID)
	defer done()
	texts, err := c.writeTexts(ctx, campaign, show)
	if err != nil && c.ctx.Err() != nil {
		c.endContent(campaign)
		return
	}
	problem := ""
	if err != nil {
		log.Printf("campaign %d: content: %v", campaign.ID, err)
		problem = contentProblem(err)
	}
	c.write(campaign, func(ctx context.Context) error {
		return c.store.FinishContent(ctx, campaign.ID, campaign.ContentAttempt, texts, problem)
	})
}

// writeTexts is composer.Stream that turns a panic into an error.
func (c *Campaigns) writeTexts(ctx context.Context, campaign db.Campaign, show func(content.Texts)) (t content.Texts, err error) {
	defer func() {
		if p := recover(); p != nil {
			logPanic("writing", p)
			err = fmt.Errorf("panic while writing")
		}
	}()
	return composer.Stream(ctx, c.recording(campaign.ID, db.ForContent, campaign.ContentAttempt),
		campaign.Brief, show, campaign.Channels, answersOf(campaign.Rounds)...)
}

func (c *Campaigns) endContent(campaign db.Campaign) {
	c.write(campaign, func(ctx context.Context) error {
		return c.store.EndContent(ctx, campaign.ID, campaign.ContentAttempt)
	})
}

// refused answers a change that the store did not take. general is shown when
// the reason is no refusal.
func refused(w http.ResponseWriter, err error, general string) {
	if errors.Is(err, db.ErrNoCampaign) {
		writeError(w, http.StatusNotFound, noCampaign)
		return
	}
	for reason, text := range refusals {
		if errors.Is(err, reason) {
			writeError(w, http.StatusConflict, text)
			return
		}
	}
	log.Print(err)
	writeError(w, http.StatusInternalServerError, general)
}

// refusals is what the screen says about each reason of the store.
var refusals = map[error]string{
	db.ErrNotReady:       "Kampanyanın segmenti henüz hazır değil.",
	db.ErrOldVersion:     "Kampanya bu arada değişti. Güncel hâline bakıp yeniden deneyin.",
	db.ErrContentRunning: "Metin şu anda hazırlanıyor.",
	db.ErrNoChannel:      "En az bir kanal açık olmalı.",
	db.ErrApproved:       "Kampanya onaylandı, artık değiştirilemez.",
	db.ErrNotApproved:    "Kampanya onaylanmadı; durdurulacak bir gönderim yok.",
	db.ErrNoText:         "Açık olan bir kanalın metni yok.",
	db.ErrTooLong:        "Bazı alıcılar için metin sınırı aşıyor.",
	db.ErrNobody:         "Bu kampanyayı alacak kimse yok.",
	db.ErrListChanged:    "Alıcı listesi değişti. Güncel sayılara bakıp yeniden onaylayın.",
	db.ErrRepeat:         "Aynı brief ya da segmentle onaylanmış bir kampanya var. Ayrıca onaylamanız gerekiyor.",
}

// versionBody reads a request body that names the version the marketer saw.
func versionBody(w http.ResponseWriter, r *http.Request, into any, version func() int) bool {
	return versionBodyUpTo(w, r, maxBody, into, version)
}

func versionBodyUpTo(w http.ResponseWriter, r *http.Request, limit int64, into any, version func() int) bool {
	status, message := readUpTo(w, r, limit, into)
	if message == "" && version() < 1 {
		status, message = http.StatusBadRequest, unreadable
	}
	if message != "" {
		writeError(w, status, message)
	}
	return message == ""
}

func (c *Campaigns) produceAgain(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	var body struct {
		Version int `json:"version"`
	}
	if !versionBody(w, r, &body, func() int { return body.Version }) {
		return
	}
	ctx, cancel := detached(r)
	defer cancel()
	var campaign db.Campaign
	var err error
	noPlace := c.inPlace(ctx, func() *job {
		if campaign, err = c.store.ClaimContent(ctx, n, body.Version); err != nil {
			return nil
		}
		return &job{run: func() { c.produce(campaign) }, cut: func() { c.endContent(campaign) }}
	})
	// Without a place, a request that would start nothing still hears why.
	if noPlace != nil {
		if err, ok = unplaced(w, noPlace, func() error {
			if err := c.store.CheckContent(ctx, n, body.Version); err != nil {
				return err
			}
			return errFull
		}); !ok {
			return
		}
	}
	if errors.Is(err, errFull) {
		writeError(w, http.StatusTooManyRequests, busyContent)
		return
	}
	if err != nil {
		refused(w, err, "Yeni metnin hazırlanmaya başlayıp başlamadığı bilinmiyor; kampanyanın durumuna bakın.")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]int64{"id": campaign.ID})
}

func (c *Campaigns) setChannels(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	var body struct {
		Version int   `json:"version"`
		SMS     *bool `json:"sms"`
		Email   *bool `json:"email"`
	}
	if !versionBody(w, r, &body, func() int {
		if body.SMS == nil || body.Email == nil {
			return 0
		}
		return body.Version
	}) {
		return
	}
	ctx, cancel := detached(r)
	defer cancel()
	_, err := c.store.SetChannels(ctx, n, body.Version, content.Channels{SMS: *body.SMS, Email: *body.Email})
	if err != nil {
		refused(w, err, "Kanalların kaydedilip kaydedilmediği bilinmiyor; kampanyanın durumuna bakın.")
		return
	}
	// Read again: the answer is the campaign as the page shows it.
	campaign, err := c.store.Campaign(ctx, n)
	if err != nil {
		refused(w, err, "Kampanya okunamadı.")
		return
	}
	writeJSON(w, http.StatusOK, fullView(campaign))
}
