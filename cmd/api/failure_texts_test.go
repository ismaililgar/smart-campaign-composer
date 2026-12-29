package main

import (
	"encoding/json"
	"strings"
	"testing"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/mockllm"
)

// Row 18, through the process: an answer of the API becomes the text that fits it.
func TestLoginOfTheProcessSaysWhatHelpsWhenClaudeFails(t *testing.T) {
	dbtest.LockAppRole(t)
	_, getenv := environment(t)
	f := newFakeAPI(t)
	base, _ := processOf(t, with(getenv, map[string]string{"ANTHROPIC_API_KEY": apiSecret, "LLM_BASE_URL": f.url}))
	for mode, want := range map[string]string{
		"401": "erişilemiyor", "529": "şu anda yanıt vermiyor", "cut": "kullanılabilir bir yanıt vermedi",
	} {
		f.set(true, mode)
		f.set(false, "")
		c := settled(t, base, post(t, base, mockllm.Examples[1]))
		var said struct{ Message string }
		_ = json.Unmarshal([]byte(c.body), &said)
		if c.State != "failed" || !strings.Contains(said.Message, want) {
			t.Errorf("segment, %s: %s %q, want %q", mode, c.State, said.Message, want)
		}
		f.set(true, "")
		f.set(false, mode)
		c = settled(t, base, post(t, base, mockllm.Examples[1]))
		if c.Content == nil || !strings.Contains(c.Content.Problem, want) {
			t.Errorf("texts, %s: %s, want %q", mode, c.body, want)
		}
	}
}
