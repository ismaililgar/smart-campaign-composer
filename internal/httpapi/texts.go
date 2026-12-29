package httpapi

// This file takes the texts the marketer typed.

import (
	"net/http"
	"strings"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
	"campaign-composer/internal/visible"
)

const textsUnknown = "Metinlerin kaydedilip kaydedilmediği bilinmiyor; kampanyanın durumuna bakın."

// setTexts stores the texts the marketer typed. They are never logged.
func (c *Campaigns) setTexts(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	var body struct {
		Version int     `json:"version"`
		SMS     *string `json:"sms"`
		Subject *string `json:"subject"`
		Body    *string `json:"body"`
	}
	if !versionBodyUpTo(w, r, maxTexts, &body, func() int { return body.Version }) {
		return
	}
	var texts content.Texts
	message := readTexts(&texts, []sentText{
		{"sms", body.SMS, &texts.SMS}, {"subject", body.Subject, &texts.Subject}, {"body", body.Body, &texts.Body},
	})
	if message != "" {
		writeError(w, http.StatusBadRequest, message)
		return
	}
	ctx, cancel := detached(r)
	defer cancel()
	campaign, err := c.store.Campaign(ctx, n)
	if err != nil {
		refused(w, err, textsUnknown)
		return
	}
	// A version to come could be the current one by the time of the save, with
	// nothing checked. An older one never is again: the store says if it repeats.
	if body.Version > campaign.Version {
		refused(w, db.ErrOldVersion, textsUnknown)
		return
	}
	if body.Version == campaign.Version {
		if message := checkTyped(texts, campaign); message != "" {
			writeError(w, http.StatusBadRequest, message)
			return
		}
	}
	if _, err := c.store.SetTexts(ctx, n, body.Version, texts); err != nil {
		refused(w, err, textsUnknown)
		return
	}
	// Read again: the answer is the campaign as the page shows it.
	if campaign, err = c.store.Campaign(ctx, n); err != nil {
		refused(w, err, "Kampanya okunamadı.")
		return
	}
	writeJSON(w, http.StatusOK, fullView(campaign))
}

// sentText is a field of a request, nil if not sent, and where it goes.
type sentText struct {
	name string
	sent *string
	into *string
}

// readTexts takes the fields that were sent. If they cannot be taken whatever the
// campaign is, it returns what the screen says.
func readTexts(t *content.Texts, fields []sentText) string {
	// Secrets first: no other sentence may repeat a piece of one.
	for _, f := range fields {
		if f.sent != nil && holdsSecret(*f.sent) {
			return fieldNames[f.name] + ": API anahtarı ya da kart numarası yazmayın."
		}
	}
	for _, f := range fields {
		if f.sent == nil {
			continue
		}
		switch {
		case !visible.Any(*f.sent):
			return sentence(content.Problem{Field: f.name, Code: "empty"})
		case strings.ContainsRune(*f.sent, 0): // the database takes none
			return sentence(content.Problem{Field: f.name, Code: "character"})
		}
		*f.into = *f.sent
	}
	if *t == (content.Texts{}) {
		return unreadable
	}
	return ""
}

// checkTyped says why t may not be stored as the texts of campaign: it must have
// those of the channels that are on, within the rules.
func checkTyped(t content.Texts, campaign db.Campaign) string {
	var all []string
	source := composer.Source(campaign.Brief, answersOf(campaign.Rounds)...)
	for _, p := range content.Check(t, campaign.Channels, source) {
		if !onlyWarns[p.Code] {
			all = append(all, sentence(p))
		}
	}
	return strings.Join(all, " ")
}
