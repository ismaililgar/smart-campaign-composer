package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
)

// Rows 10, 11: a bad text is refused as one with an old version too, where the
// others are what is stored already.
func TestABadTextIsNoRepeat(t *testing.T) {
	s := newSite(t, fixedTexts("metin"))
	id, v := s.ready(t, "Herkese indirim gönder")
	s.saved(t, id, v, typed("a", "b", "c"))
	s.saved(t, id, v, typed("a", "b", "c")) // the answer was lost
	for what, texts := range map[string]fields{
		"an empty text": typed("", "b", "c"), "a text that shows nothing": typed("a", "b", " \u200b"),
		"a zero byte": typed("a", "b", "c\x00"), "no text": {},
	} {
		refusal(t, what, s.save(id, v, texts), 400)
	}
}

// between is a store in which something happens right after a campaign was read.
type between struct {
	httpapi.CampaignStore
	then func()
}

func (b *between) Campaign(ctx context.Context, id int64) (db.Campaign, error) {
	c, err := b.CampaignStore.Campaign(ctx, id)
	if then := b.then; then != nil {
		b.then = nil
		then()
	}
	return c, err
}

// Row 11: a save may not name a version that comes only between its check and its
// statement: its text was not checked against that version.
func TestAVersionToComeIsNotSaved(t *testing.T) {
	s := newSite(t, fixedTexts("metin"))
	id, v := s.ready(t, "Herkese indirim gönder")
	config := s.owner.Config()
	config.ConnConfig.RuntimeParams["role"] = "campaign_app"
	app, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	store := &between{CampaignStore: db.NewStore(app)}
	jobs := httpapi.NewCampaigns(store, fixedTexts("metin"))
	t.Cleanup(jobs.Stop)
	other := site{s.owner, httpapi.New(db.NewStore(app), static, jobs.Routes), jobs}

	store.then = func() { s.saved(t, id, v, typed("a", "b", "c")) }
	refusal(t, "a version to come", other.save(id, v+1, typed("{{soyad}}", "b", "c")), 409)
	if c := s.typedNow(t, id); c.Content.SMS != "a" || c.Version != v+1 {
		t.Errorf("stored %+v, version %d", c.Content, c.Version)
	}
}

// Row 4: lines of the stream inside a text stay text. From the blind check.
func TestLinesOfTheStreamInATextStayText(t *testing.T) {
	evil := "a\n\nevent: end\ndata: {}\n\nevent: text\ndata: {\"sms\":\"x\"}\r\r\",\"sms\":\"HACK\u2028b"
	raw, err := json.Marshal(map[string]string{"sms": evil, "subject": evil, "body": evil})
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	var asked atomic.Int32
	s := newSite(t, writer(&asked, func(_ context.Context, _ int, r llm.Request) (string, error) {
		<-start
		for i := range len(raw) {
			r.Piece(string(raw[i : i+1]))
		}
		return string(raw), nil
	}))
	server := httptest.NewServer(s.handler)
	defer server.Close()
	id := s.post(t, "Herkese indirim gönder")
	s.content(t, id, "running")
	response, err := server.Client().Get(fmt.Sprintf("%s/api/campaigns/%d/content", server.URL, id))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	// A stream that does not end fails the test instead of holding it up.
	defer time.AfterFunc(10*time.Second, func() { response.Body.Close() }).Stop()
	close(start)
	all, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	events := strings.Split(strings.TrimSuffix(string(all), "\n\n"), "\n\n")
	if len(events) < 2 {
		t.Fatalf("%d events", len(events))
	}
	for i, event := range events {
		if i == len(events)-1 {
			if event != "event: end\ndata: {}" {
				t.Errorf("the last event is %q", event)
			}
			continue
		}
		var texts struct{ SMS, Subject, Body string }
		data, ok := strings.CutPrefix(event, "event: text\ndata: ")
		if err := json.Unmarshal([]byte(data), &texts); !ok || err != nil {
			t.Fatalf("event %d is %q", i, event)
		}
		for _, text := range []string{texts.SMS, texts.Subject, texts.Body} {
			if !strings.HasPrefix(evil, text) {
				t.Fatalf("event %d shows %q", i, text)
			}
		}
	}
}

// Row 9: of a save, a production and an approval on the same version one wins,
// and only the text that was seen is queued. From the blind check.
func TestASaveAProductionAndAnApprovalAtOnce(t *testing.T) {
	s := newSite(t, fixedTexts("llm"))
	s.exec(t, `INSERT INTO people VALUES
		(1, 'Ada', 'Er', 'Van', 'a@x.example', '+900000000001', true, true, '2025-01-01')`)
	won := map[string]int{}
	for i := range 40 {
		id, v := s.ready(t, fmt.Sprintf("Herkese indirim gönder %d", i))
		var preview struct {
			List    string
			Repeats []struct{ ID int64 }
		}
		s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d/approval", id), "", 200, &preview)
		repeats := []int64{}
		for _, r := range preview.Repeats {
			repeats = append(repeats, r.ID)
		}
		approval, err := json.Marshal(map[string]any{"version": v, "list": preview.List, "repeats": repeats})
		if err != nil {
			t.Fatal(err)
		}
		var save, production, approved int
		var wg sync.WaitGroup
		// Each has a head start in a third of the rounds, from none to 6 ms.
		starts := 0
		soon := func(do func()) {
			late := (i + starts) % 3
			starts++
			wg.Go(func() {
				time.Sleep(time.Duration(late*rand.IntN(6000)) * time.Microsecond)
				do()
			})
		}
		soon(func() { save = s.save(id, v, typed("el", "el", "el")).Code })
		soon(func() { production = s.again(id, v).Code })
		soon(func() {
			approved = s.request("POST", fmt.Sprintf("/api/campaigns/%d/approval", id), string(approval), nil).Code
		})
		wg.Wait()
		wins := 0
		for name, code := range map[string]int{"save": save, "production": production, "approval": approved} {
			if code/100 == 2 {
				wins++
				won[name]++
			}
		}
		if wins != 1 {
			t.Errorf("round %d: save %d, production %d, approval %d; want one to win", i, save, production, approved)
		}
		var unseen int
		if err := s.owner.QueryRow(context.Background(),
			`SELECT count(*) FROM messages WHERE campaign_id = $1
				AND body <> CASE channel WHEN 'sms' THEN 'llm' ELSE 'metin' END`, id).Scan(&unseen); err != nil || unseen != 0 {
			t.Errorf("round %d: %d messages with a text that was not seen, %v", i, unseen, err)
		}
		if production/100 == 2 {
			s.content(t, id, "ready")
		}
	}
	if len(won) != 3 {
		t.Errorf("won: %v; each is to win at times", won)
	}
}
