package httpapi_test

import (
	"context"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/llm"
)

// An LLM that does not stop writing is stopped: little reaches the browser, the
// earlier text stays and the page says why.
func TestAnAnswerWithoutAnEndCostsLittle(t *testing.T) {
	var asked, pieces atomic.Int32
	start := make(chan struct{})
	s := newSite(t, writer(&asked, func(ctx context.Context, n int, r llm.Request) (string, error) {
		if n == 1 {
			return textsOf("ilk", "ilk", "ilk"), nil
		}
		<-start
		r.Piece(`{"body":"`)
		for i := 0; i < 25_000 && ctx.Err() == nil; i++ { // 200,000 letters
			pieces.Add(1)
			r.Piece("şşşşşşşş")
		}
		return `{"body":"` + strings.Repeat("ş", 200_000) + `","subject":"k","sms":"s"}`, ctx.Err()
	}))
	server := httptest.NewServer(s.handler)
	defer server.Close()
	id, v := s.ready(t, "Herkese indirim gönder")
	s.produceAgain(t, id, v)
	response, err := server.Client().Get(fmt.Sprintf("%s/api/campaigns/%d/content", server.URL, id))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	defer time.AfterFunc(50*time.Second, func() { response.Body.Close() }).Stop()
	close(start)
	sent, err := io.Copy(io.Discard, response.Body)
	if err != nil {
		t.Fatal(err)
	}
	s.content(t, id, "failed")
	c := s.typedNow(t, id).Content
	if c.SMS != "ilk" || c.Body != "ilk" || !strings.Contains(c.Problem, "E-posta metni: Metin çok uzun.") {
		t.Errorf("%+v; want the earlier texts and why the new one failed", c)
	}
	if n := pieces.Load(); n > 2*501 {
		t.Errorf("%d pieces of 8 letters were written, want at most 501 in each of two tries", n)
	}
	t.Logf("%d bytes reached the browser", sent)
	if sent > 6_000_000 {
		t.Errorf("%d bytes reached the browser, want at most 6,000,000", sent)
	}
}
