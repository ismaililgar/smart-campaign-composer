package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/mockllm"
)

// Row 55: the marketer approves by these numbers.

// Cities with numbers of their own: with both permissions, SMS only, email only,
// none.
var peopleByCity = map[string][4]int{"İzmir": {2, 1, 0, 1}, "Ankara": {0, 4, 1, 0}, "Van": {1, 0, 6, 2}}

const reachable = `"reachable":{"sms":8,"email":10,"total":15}`

// counted by hand from peopleByCity.
var audiences = map[string]string{
	"İzmir'de yaşayan müşterilere indirim gönder":             `{"selected":{"sms":3,"email":2,"total":3},` + reachable + `,"everyone":false}`,
	"Ankara'da yaşayan müşterilere indirim gönder":            `{"selected":{"sms":4,"email":1,"total":5},` + reachable + `,"everyone":false}`,
	"Van'da yaşayan müşterilere indirim gönder":               `{"selected":{"sms":1,"email":7,"total":7},` + reachable + `,"everyone":false}`,
	"Ankara veya İzmir'de yaşayan müşterilere indirim gönder": `{"selected":{"sms":7,"email":3,"total":8},` + reachable + `,"everyone":false}`,
	"Herkese indirim gönder":                                  `{"selected":{"sms":8,"email":10,"total":15},` + reachable + `,"everyone":true}`,
}

// ask is s.send for any goroutine.
func (s site) ask(method, path, body string) (int, string) {
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func TestTheNumbersOfCampaignsReadAtOnceAreTheirOwn(t *testing.T) {
	s := newSite(t, httpapi.LLM{Client: mockllm.New()})
	n := 0
	for city, people := range peopleByCity {
		for kind, count := range people {
			for range count {
				n++
				s.exec(t, "INSERT INTO people VALUES ($1, 'Ada', 'Er', $2, $3, $4, $5, $6, '2025-01-01')", n, city,
					fmt.Sprintf("p%d@x.example", n), fmt.Sprintf("+900000000%03d", n), kind == 0 || kind == 1,
					kind == 0 || kind == 2)
			}
		}
	}
	type ready struct {
		path, brief string
	}
	var campaigns []ready
	for brief := range audiences {
		id := s.post(t, brief)
		if c := s.settled(t, id); c.State != "ready" {
			t.Fatalf("%q: %+v", brief, c)
		}
		campaigns = append(campaigns, ready{fmt.Sprintf("/api/campaigns/%d/recipients", id), brief})
	}
	other := s.post(t, "merhaba") // one that can be tried again and again
	s.settled(t, other)

	count := func(c ready) {
		if status, body := s.ask("GET", c.path, ""); status != 200 || body != audiences[c.brief] {
			t.Errorf("%q: %d %s, want %s", c.brief, status, body, audiences[c.brief])
		}
	}
	stop := make(chan struct{})
	var readers, changing sync.WaitGroup
	// Campaigns change meanwhile: new ones are prepared and counted, one is retried.
	changing.Go(func() {
		for {
			for _, c := range campaigns {
				select {
				case <-stop:
					return
				default:
				}
				s.ask("POST", fmt.Sprintf("/api/campaigns/%d/segment", other), "")
				body, _ := json.Marshal(map[string]string{"brief": c.brief})
				status, answer := s.ask("POST", "/api/campaigns", string(body))
				var created struct{ ID int64 }
				json.Unmarshal([]byte(answer), &created)
				if status != 201 {
					t.Errorf("a new campaign: %d %s", status, answer)
					return
				}
				path := fmt.Sprintf("/api/campaigns/%d", created.ID)
				for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(2 * time.Millisecond) {
					if _, one := s.ask("GET", path, ""); strings.Contains(one, `"state":"ready"`) {
						break
					}
					if time.Now().After(deadline) {
						t.Errorf("campaign %d is not ready", created.ID)
						return
					}
				}
				count(ready{path + "/recipients", c.brief})
			}
		}
	})
	for reader := range 10 {
		readers.Go(func() {
			for i := range 40 {
				count(campaigns[(reader+i)%len(campaigns)])
				if t.Failed() {
					return
				}
			}
		})
	}
	readers.Wait()
	close(stop)
	changing.Wait()
}
