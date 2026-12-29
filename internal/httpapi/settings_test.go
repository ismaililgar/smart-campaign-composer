package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"campaign-composer/internal/composer"
)

const tonedBrief = "Herkese samimi ama kısa bir sms ve e-posta gönder, Türkçe olsun"

// proposing is an LLM that gives everyone with these keys beside.
func proposing(keys string) *model {
	return &model{segment: func(context.Context, firstMessage) (string, string, error) {
		return composer.ProposeSegment, `{"everyone":true,"items":[]` + keys + `}`, nil
	}}
}

func settings(channel string, channelDefault bool, tone string, toneDefault, turkishDefault bool) []setting {
	return []setting{
		{"Kanal", channel, channelDefault},
		{"Ton", tone, toneDefault},
		{"Dil", "Türkçe", turkishDefault},
	}
}

// Rows 16 to 18: what the page shows of the channels, the tone and the language.
func TestTheSettingsSayWhatIsADefault(t *testing.T) {
	const neutral = "nötr ve kısa"
	const quoted = "“samimi ama kısa”"
	for name, c := range map[string]struct {
		keys       string
		sms, email bool
		want       []setting
	}{
		"nothing sent": {"", true, true, settings("SMS ve e-posta", true, neutral, true, true)},
		"all null": {`,"channels":null,"language":null,"tone":null`, true, true,
			settings("SMS ve e-posta", true, neutral, true, true)},
		"sms only":   {`,"channels":["sms"]`, true, false, settings("SMS", false, neutral, true, true)},
		"email only": {`,"channels":["email"]`, false, true, settings("E-posta", false, neutral, true, true)},
		"both named": {`,"channels":["email","sms"]`, true, true, settings("SMS ve e-posta", false, neutral, true, true)},
		"a tone":     {`,"tone":"samimi ama kısa"`, true, true, settings("SMS ve e-posta", true, quoted, false, true)},
		"Turkish":    {`,"language":"tr"`, true, true, settings("SMS ve e-posta", true, neutral, true, false)},
		"everything": {`,"channels":["sms"],"language":"tr","tone":"samimi ama kısa"`, true, false,
			settings("SMS", false, quoted, false, false)},
	} {
		t.Run(name, func(t *testing.T) {
			s := modelSite(t, proposing(c.keys))
			id := s.post(t, tonedBrief)
			v := s.reaches(t, id, "ready")
			if !slices.Equal(v.Settings, c.want) {
				t.Errorf("settings %+v, want %+v", v.Settings, c.want)
			}
			got := s.content(t, id, "ready", "failed")
			if got.Channels == nil || got.Channels.SMS != c.sms || got.Channels.Email != c.email {
				t.Errorf("channels %+v, want sms %v, email %v", got.Channels, c.sms, c.email)
			}
			// The texts are written for the channels that are on, and only them.
			if (got.Content.SMS != "") != c.sms || (got.Content.Body != "") != c.email {
				t.Errorf("content %+v", got.Content)
			}
		})
	}
}

// Row 16: the channel shows what is on now; a choice of the marketer is no default.
func TestTheChannelSettingFollowsTheMarketer(t *testing.T) {
	for name, c := range map[string]struct {
		keys       string
		sms, email bool
		want       setting
	}{
		"both by default, email off": {"", true, false, setting{"Kanal", "SMS", false}},
		"both by default, sms off":   {"", false, true, setting{"Kanal", "E-posta", false}},
		"both by default, kept":      {"", true, true, setting{"Kanal", "SMS ve e-posta", true}},
		"sms of the brief, both on":  {`,"channels":["sms"]`, true, true, setting{"Kanal", "SMS ve e-posta", false}},
	} {
		t.Run(name, func(t *testing.T) {
			s := modelSite(t, proposing(c.keys))
			id := s.post(t, tonedBrief)
			s.reaches(t, id, "ready")
			version := s.content(t, id, "ready", "failed").Version
			var v asked
			s.send(t, "PUT", fmt.Sprintf("/api/campaigns/%d/channels", id),
				fmt.Sprintf(`{"version":%d,"sms":%v,"email":%v}`, version, c.sms, c.email), 200, &v)
			for _, shown := range []asked{v, s.view(t, id)} {
				if len(shown.Settings) != 3 || shown.Settings[0] != c.want {
					t.Errorf("settings %+v, want %+v first", shown.Settings, c.want)
				}
			}
		})
	}
}

// Row 17: the tone may be quoted from a typed answer, never from an option.
func TestATonePhraseIsOfTheMarketer(t *testing.T) {
	for name, c := range map[string]struct{ answer, state string }{
		"typed":     {`{"text":"neşeli bir dille herkese"}`, "ready"},
		"an option": {`{"option":1}`, "failed"},
	} {
		t.Run(name, func(t *testing.T) {
			m := &model{segment: func(_ context.Context, f firstMessage) (string, string, error) {
				if len(f.Clarifications) == 0 {
					return composer.AskClarification,
						`{"questions":[{"kind":"no_audience","phrase":null,"options":["neşeli bir dille","B"]}]}`, nil
				}
				return composer.ProposeSegment, `{"everyone":true,"items":[],"tone":"neşeli bir dille"}`, nil
			}}
			s := modelSite(t, m)
			id := open(t, s)
			s.answerWith(t, id, `{"round":1,"answers":[`+c.answer+`]}`, 202)
			v := s.reaches(t, id, c.state)
			want := setting{"Ton", "“neşeli bir dille”", false}
			if c.state == "ready" && (len(v.Settings) != 3 || v.Settings[1] != want) {
				t.Errorf("settings %+v", v.Settings)
			}
			if c.state == "failed" && v.Settings != nil {
				t.Errorf("settings %+v", v.Settings)
			}
		})
	}
}

// Rows 16 to 18: a value that is not of the closed lists gives no rule.
func TestAValueThatIsNotAllowedGivesNoCampaign(t *testing.T) {
	long := strings.Repeat("a", 61)
	quoted, _ := json.Marshal(long)
	for name, keys := range map[string]string{
		"no channel":             `,"channels":[]`,
		"an unknown channel":     `,"channels":["push"]`,
		"a channel twice":        `,"channels":["sms","sms"]`,
		"channel not in a list":  `,"channels":"sms"`,
		"another language":       `,"language":"en"`,
		"an empty language":      `,"language":""`,
		"a tone nobody wrote":    `,"tone":"resmi"`,
		"an empty tone":          `,"tone":""`,
		"a tone over the length": `,"tone":` + string(quoted),
		"a repeated key":         `,"tone":null,"tone":null`,
		"a default of the LLM":   `,"default":true`,
	} {
		t.Run(name, func(t *testing.T) {
			m := proposing(keys)
			s := modelSite(t, m)
			id := s.post(t, tonedBrief+" "+long)
			v := s.reaches(t, id, "failed")
			if v.Settings != nil || v.Conditions != nil || m.asked() != 5 {
				t.Errorf("%+v after %d calls", v, m.asked())
			}
		})
	}
}
