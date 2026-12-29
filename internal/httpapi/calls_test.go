package httpapi_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/db"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
)

// recorded is a row of llm_calls.
type recorded struct {
	Campaign                     int64
	Purpose                      string
	Attempt                      int
	Model                        string
	Input, Output, Read, Written int64
	Ended                        string
}

func (s site) recorded(t *testing.T) []recorded {
	t.Helper()
	rows, err := s.owner.Query(context.Background(), `SELECT campaign_id, purpose, attempt, model,
		input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, ended FROM llm_calls ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[recorded])
	if err != nil {
		t.Fatalf("read the recorded calls: %v", err)
	}
	return all
}

// named is a site whose store records under the name of a model.
func named(t *testing.T, model string, m client) site {
	t.Helper()
	return newSite(t, httpapi.LLM{}).restarted(t, m, func(s *db.Store) httpapi.CampaignStore {
		s.Model = model
		return s
	})
}

func usage(n int64) llm.Usage {
	return llm.Usage{Input: n, Output: n + 1, CacheRead: n + 2, CacheWrite: n + 3}
}

// Row 16: one row for each call, those of a refused call and of a second try too.
func TestEveryCallIsRecordedWithItsTokens(t *testing.T) {
	t.Parallel()
	n := 0
	s := named(t, "claude-test", func(_ context.Context, r llm.Request) (llm.Response, error) {
		n++
		response := llm.Response{Usage: usage(int64(n) * 10)}
		switch n {
		case 1: // no call: the loop asks again
		case 2:
			response.Calls = []llm.ToolCall{{ID: "1", Name: composer.ProposeSegment, Input: []byte(`{"everyone":true,"items":[]}`)}}
		case 3:
			response.Text = "no JSON"
		default:
			response.Text = numbered(n)
		}
		return response, nil
	})
	id := s.post(t, simpleBrief)
	ready := s.content(t, id, "ready")
	s.produceAgain(t, id, ready.Version)
	s.content(t, id, "ready")
	want := []recorded{
		{id, "segment", 1, "claude-test", 10, 11, 12, 13, "answered"},
		{id, "segment", 1, "claude-test", 20, 21, 22, 23, "answered"},
		{id, "content", 1, "claude-test", 30, 31, 32, 33, "answered"},
		{id, "content", 1, "claude-test", 40, 41, 42, 43, "answered"},
		{id, "content", 2, "claude-test", 50, 51, 52, 53, "answered"},
	}
	if got := s.recorded(t); !reflect.DeepEqual(got, want) {
		t.Errorf("recorded\n%v, want\n%v", got, want)
	}
}

// Row 16: a call that failed has cost what it had read and written until then.
func TestAFailedCallIsRecordedWithItsEnd(t *testing.T) {
	t.Parallel()
	failed := func(kind llm.ErrorKind, cause error) error {
		return &llm.CallError{Kind: kind, Reason: "test", Usage: usage(5), Err: cause}
	}
	for name, c := range map[string]struct {
		err   error
		panic bool
		want  string
		cost  llm.Usage
	}{
		"busy":           {err: failed(llm.Busy, nil), want: "busy", cost: usage(5)},
		"access":         {err: failed(llm.Access, nil), want: "access", cost: usage(5)},
		"refused":        {err: failed(llm.Refused, nil), want: "refused", cost: usage(5)},
		"broken":         {err: failed(llm.Broken, nil), want: "broken", cost: usage(5)},
		"the time":       {err: failed(llm.Busy, context.DeadlineExceeded), want: "time_over", cost: usage(5)},
		"ended by us":    {err: failed(llm.Busy, context.Canceled), want: "ended_by_us", cost: usage(5)},
		"the mock":       {err: llm.NotRecognized{Word: "x"}, want: "brief_not_readable"},
		"another error":  {err: errors.New("what is this"), want: "broken"},
		"a panic inside": {panic: true, want: "broken"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := named(t, "m", func(context.Context, llm.Request) (llm.Response, error) {
				if c.panic {
					panic("the client is broken")
				}
				return llm.Response{}, c.err
			})
			id := s.post(t, simpleBrief)
			s.settled(t, id)
			want := []recorded{{id, "segment", 1, "m", c.cost.Input, c.cost.Output, c.cost.CacheRead, c.cost.CacheWrite, c.want}}
			if got := s.recorded(t); !reflect.DeepEqual(got, want) {
				t.Errorf("recorded %v, want %v", got, want)
			}
		})
	}
}

// Row 16: an answer that grows too long is ended by us, and has cost something.
func TestATextEndedByUsIsRecorded(t *testing.T) {
	t.Parallel()
	s := named(t, "m", func(ctx context.Context, r llm.Request) (llm.Response, error) {
		if r.Output == nil {
			return calls(composer.ProposeSegment, `{"everyone":true,"items":[]}`)(ctx, r)
		}
		for ctx.Err() == nil {
			r.Piece(strings.Repeat("a", 1000))
		}
		return llm.Response{}, &llm.CallError{Kind: llm.Busy, Usage: usage(7), Err: ctx.Err()}
	})
	id := s.post(t, simpleBrief)
	s.content(t, id, "failed")
	got := s.recorded(t)
	if len(got) != 3 {
		t.Fatalf("recorded %v, want the segment and two tries of the text", got)
	}
	for _, r := range got[1:] {
		if r.Ended != "ended_by_us" || r.Input != 7 || r.Output != 8 {
			t.Errorf("recorded %v, want ended_by_us with its tokens", r)
		}
	}
}

// Row 16, path 7: the process stops in the middle of a call that costs money.
func TestACallCutByTheEndOfTheProcessIsRecorded(t *testing.T) {
	t.Parallel()
	asked := make(chan struct{})
	s := named(t, "m", func(ctx context.Context, _ llm.Request) (llm.Response, error) {
		close(asked)
		<-ctx.Done()
		return llm.Response{}, &llm.CallError{Kind: llm.Busy, Usage: usage(9), Err: ctx.Err()}
	})
	id := s.post(t, simpleBrief)
	<-asked
	s.jobs.Stop()
	want := []recorded{{id, "segment", 1, "m", 9, 10, 11, 12, "ended_by_us"}}
	if got := s.recorded(t); !reflect.DeepEqual(got, want) {
		t.Errorf("recorded %v, want %v", got, want)
	}
}

// deafStore cannot record a call: at once, or only when the time for it is over.
type deafStore struct {
	*db.Store
	hangs    bool
	recorded chan struct{}
}

func (d *deafStore) RecordCall(ctx context.Context, _ db.Call) error {
	d.recorded <- struct{}{}
	if d.hangs {
		<-ctx.Done()
	}
	return fmt.Errorf("no record: %w", errStore)
}

// Row 16: a campaign does not fail because its cost could not be written down.
func TestACampaignGoesOnWithoutTheRecord(t *testing.T) {
	t.Parallel()
	for name, hangs := range map[string]bool{"an error": false, "a database that hangs": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tried := make(chan struct{}, 10)
			s := newSite(t, httpapi.LLM{}).restarted(t, client(func(_ context.Context, r llm.Request) (llm.Response, error) {
				if r.Output != nil {
					return llm.Response{Text: numbered(1)}, nil
				}
				return calls(composer.ProposeSegment, `{"everyone":true,"items":[]}`)(context.Background(), r)
			}), func(s *db.Store) httpapi.CampaignStore { return &deafStore{s, hangs, tried} })
			began := time.Now()
			s.content(t, s.post(t, simpleBrief), "ready")
			if len(tried) != 2 {
				t.Errorf("%d calls were to be recorded, want 2", len(tried))
			}
			// 60 s of work, the record and 5 s to store the result have to end
			// before the attempt does, after 70 s.
			if took := time.Since(began); took > 2*4*time.Second {
				t.Errorf("two records that hang took %s, want less than 4 s each", took)
			}
		})
	}
}
