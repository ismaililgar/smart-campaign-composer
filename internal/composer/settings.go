package composer

// This file reads what propose_segment says beside the rule. What it leaves out
// the backend fills with its own default; the LLM cannot name one.

import (
	"encoding/json"

	"campaign-composer/internal/content"
)

// readSettings reads channels, language and tone into result. A key that is
// absent is the same as null. An input that is no object is left to ParseRule.
func readSettings(input json.RawMessage, texts []string, result *Result, found *problems) {
	var values map[string]json.RawMessage
	if json.Unmarshal(input, &values) != nil {
		return
	}
	if value := values["channels"]; !absent(value) {
		var list []string
		on, ok := content.Channels{}, json.Unmarshal(value, &list) == nil && len(list) > 0
		for _, channel := range list {
			switch {
			case channel == "sms" && !on.SMS:
				on.SMS = true
			case channel == "email" && !on.Email:
				on.Email = true
			default:
				ok = false
			}
		}
		if ok {
			result.Channels = &on
		} else {
			found.add("", "invalid_value", `channels must be null or a list of "sms" and "email", each at most once.`)
		}
	}
	if value := values["language"]; !absent(value) {
		var language string
		if json.Unmarshal(value, &language) != nil || language != "tr" {
			found.add("", "invalid_value", `language must be "tr" or null; report another language as unsupported.`)
		}
		result.Turkish = language == "tr"
	}
	if value := values["tone"]; !absent(value) {
		tone, wrong := readPhrase(value, texts)
		if wrong != "" {
			found.add("", "invalid_value", "tone %s.", wrong)
		}
		result.Tone = tone
	}
}
