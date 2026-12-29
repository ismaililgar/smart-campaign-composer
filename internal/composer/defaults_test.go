package composer_test

// Rows 16-18: what the brief says about channel, language and tone. Nil, false
// and "" leave it to the default of the backend, which the LLM cannot name.

import (
	"reflect"
	"strings"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
)

const toneBrief = "İzmir'dekilere samimi  ama kısa bir mesaj gönder, yalnız SMS olsun"

// proposal is the good rule with more keys.
func proposal(more string) string {
	return strings.TrimSuffix(validInput, "}") + "," + more + "}"
}

func settled(t *testing.T, input string, answers ...composer.Answer) composer.Result {
	t.Helper()
	result := taken(t, toneBrief, composer.ProposeSegment, input, answers...)
	if _, ok := result.Rule.Root(); !ok {
		t.Errorf("%s: no rule", input)
	}
	return result
}

// Pinning: nothing stated is the zero value.
func TestNothingStatedLeavesTheDefaults(t *testing.T) {
	for _, input := range []string{validInput, proposal(`"channels":null,"language":null,"tone":null`)} {
		result := settled(t, input)
		if result.Channels != nil || result.Turkish || result.Tone != "" {
			t.Errorf("%s: channels %+v, turkish %v, tone %q; want none", input, result.Channels, result.Turkish, result.Tone)
		}
	}
}

// Row 16.
func TestTheChannelsTheBriefNames(t *testing.T) {
	for list, want := range map[string]content.Channels{
		`["sms"]`:         {SMS: true},
		`["email"]`:       {Email: true},
		`["sms","email"]`: {SMS: true, Email: true},
		`["email","sms"]`: {SMS: true, Email: true},
	} {
		result := settled(t, proposal(`"channels":`+list))
		if !reflect.DeepEqual(result.Channels, &want) || result.Turkish || result.Tone != "" {
			t.Errorf("%s: got %+v, turkish %v, tone %q; want %+v alone", list, result.Channels, result.Turkish, result.Tone, want)
		}
	}
}

// Row 16.
func TestChannelsOutsideTheListGoBack(t *testing.T) {
	for _, list := range []string{
		`[]`, `["push"]`, `["sms","push"]`, `["SMS"]`, `["e-mail"]`, `[""]`, `["sms","sms"]`,
		`["email","sms","email"]`, `[null]`, `[1]`, `"sms"`, `{"sms":true}`, `true`,
	} {
		sentBack(t, toneBrief, composer.ProposeSegment, proposal(`"channels":`+list))
	}
	sentBack(t, toneBrief, composer.ProposeSegment, proposal(`"channels":["sms"],"channels":["email"]`))
}

// Row 18.
func TestTheLanguageIsTurkishOrUnstated(t *testing.T) {
	result := settled(t, proposal(`"language":"tr"`))
	if !result.Turkish || result.Channels != nil || result.Tone != "" {
		t.Errorf("got channels %+v, turkish %v, tone %q; want Turkish alone", result.Channels, result.Turkish, result.Tone)
	}
	for _, value := range []string{`"en"`, `"de"`, `"TR"`, `"Türkçe"`, `""`, `true`, `1`, `["tr"]`} {
		sentBack(t, toneBrief, composer.ProposeSegment, proposal(`"language":`+value))
	}
}

// Row 17.
func TestTheToneIsQuotedFromWhatTheMarketerWrote(t *testing.T) {
	answer := composer.Answer{Question: "Nasıl bir ton?", Text: "resmi olsun", Typed: true}
	for _, tone := range []string{"samimi  ama kısa", "samimi ama kısa", "kısa", "resmi"} {
		result := settled(t, proposal(`"tone":"`+tone+`"`), answer)
		got, want := strings.Join(strings.Fields(result.Tone), " "), strings.Join(strings.Fields(tone), " ")
		if got != want || result.Channels != nil || result.Turkish {
			t.Errorf("%q: got tone %q, channels %+v, turkish %v", tone, result.Tone, result.Channels, result.Turkish)
		}
	}
}

// Row 17.
func TestAToneTheMarketerDidNotWriteGoesBack(t *testing.T) {
	option := composer.Answer{Question: "Nasıl bir ton olsun, coşkulu mu?", Text: "resmi olsun"}
	for _, value := range []string{
		`"neşeli"`, `"Samimi"`, `"nötr ve kısa"`, `"resmi"`, `"coşkulu"`, `""`, `" "`, `5`, `true`, `["kısa"]`,
	} {
		sentBack(t, toneBrief, composer.ProposeSegment, proposal(`"tone":`+value), option)
	}
}

// Row 17: the tone is a phrase like the others, with their limit and checks.
func TestTheToneHasTheLimitsOfAPhrase(t *testing.T) {
	at, over := strings.Repeat("ğ", 60), strings.Repeat("ğ", 61)
	brief := "İzmir " + over + " " + at
	result := taken(t, brief, composer.ProposeSegment, proposal(`"tone":"`+at+`"`))
	if result.Tone != at {
		t.Errorf("got %q", result.Tone)
	}
	sentBack(t, brief, composer.ProposeSegment, proposal(`"tone":"`+over+`"`))
	for _, tone := range []string{"şifrenizi yazın", "shop.com/kod"} {
		sentBack(t, "İzmir "+tone, composer.ProposeSegment, proposal(`"tone":"`+tone+`"`))
	}
}

// Rows 16-18: the schema offers the three, each with its closed list.
func TestTheSchemaOfTheProposalHasChannelLanguageAndTone(t *testing.T) {
	r := request(t)
	for _, tool := range r.Tools {
		if tool.Name != composer.ProposeSegment {
			continue
		}
		var s struct{ Properties map[string]any }
		decodeInto(t, tool.Schema, &s)
		for key, values := range map[string][]string{"channels": {"sms", "email"}, "language": {"tr"}, "tone": nil} {
			property, ok := s.Properties[key]
			if !ok {
				t.Errorf("no %s in the schema", key)
				continue
			}
			got := enumValues(property)
			if len(got) != len(values) || strings.Join(got, " ") != strings.Join(values, " ") {
				t.Errorf("%s lists %v, want %v", key, got, values)
			}
		}
	}
}
