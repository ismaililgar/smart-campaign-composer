package main

import (
	"encoding/binary"
	"fmt"
	"sync/atomic"
	"testing"

	"campaign-composer/internal/db/dbtest"
)

// The answers are stored, and the page must not say that they are not.
func TestLoginOfTheProcessThatLosesTheAnswerToAnswers(t *testing.T) {
	t.Parallel()
	for name, cut := range answers {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dbtest.ShareAppRole(t)
			observer, direct := environment(t)
			p, getenv := proxied(t, direct)
			var asked atomic.Int32
			base, _ := serving(t, getenv, counted{&asked})
			id := post(t, base, ambiguous)
			reaches(t, base, id, "question")
			before := asked.Load()
			url := fmt.Sprintf("%s/api/campaigns/%d/answers", base, id)
			const text = "son sepetten sonra almayanlar"
			const body = `{"round":1,"answers":[{"text":"` + text + `"}]}`

			caught := p.catch(text, true)
			done := posting(url, body, "")
			h := wait(t, caught)
			stored(t, observer, 2, "preparing")
			lose(t, h, cut, done, "Cevapların kaydedilip kaydedilmediği bilinmiyor; kampanyanın durumuna bakın.")

			if again := <-posting(url, body, ""); again.status != 200 || again.body != fmt.Sprintf(`{"id":%d}`, id) {
				t.Errorf("the same answers again: %d %s, want 200 with %d", again.status, again.body, id)
			}
			stored(t, observer, 2, "preparing")
			if n := asked.Load(); n != before {
				t.Errorf("the LLM was asked %d times for an attempt that did not run", n-before)
			}
		})
	}
}

// The production is stored as begun, and the page must not say that it is not.
func TestLoginOfTheProcessThatLosesTheAnswerToANewText(t *testing.T) {
	t.Parallel()
	for name, cut := range answers {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dbtest.ShareAppRole(t)
			observer, direct := environment(t)
			p, getenv := proxied(t, direct)
			model := countedWrites{newWrites("yenimetin"), &atomic.Int32{}}
			base, _ := serving(t, getenv, model)
			id := earlier(t, observer)
			url := fmt.Sprintf("%s/api/campaigns/%d/content", base, id)

			// Only the claim has the id and the version as its parameters.
			param := binary.BigEndian.AppendUint64([]byte{0, 0, 0, 8}, uint64(id))
			param = binary.BigEndian.AppendUint32(append(param, 0, 0, 0, 4), 1)
			caught := p.catch(string(param), true)
			done := posting(url, `{"version":1}`, "")
			h := wait(t, caught)
			if n := h.updated(t); n != "1" {
				t.Fatalf("the claim changed %s rows, want 1", n)
			}
			lose(t, h, cut, done, "Yeni metnin hazırlanmaya başlayıp başlamadığı bilinmiyor; kampanyanın durumuna bakın.")

			if again := <-posting(url, `{"version":1}`, ""); again.status != 409 {
				t.Errorf("again: %d %s, want 409", again.status, again.body)
			}
			contentOf(t, base, id, "running")
			if n := model.asked.Load(); n != 0 {
				t.Errorf("the LLM was asked %d times for a production that did not run", n)
			}
		})
	}
}
