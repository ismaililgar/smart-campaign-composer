package httpapi_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockllm"
	"campaign-composer/internal/person"
)

// Row 41: over HTTP a condition without a time is never stored as a rule.
func TestAConditionWithoutATimeIsNotStoredAsARule(t *testing.T) {
	s := newSite(t, httpapi.LLM{Client: mockllm.New()})
	const cart = "son 30 günde sepetine ürün ekleyen"
	for _, written := range []string{
		"sepetine ürün ekleyen", "sepetine ürün eklemeyen", "alışveriş yapan", "alışveriş yapmayan",
		"sipariş veren", "sipariş vermeyen", "sepetine ürün ekleyip alışveriş yapmayan",
		"sepetine ürün ekleyen ve alışveriş yapmayan", "sepetine ürün ekleyen ama alışveriş yapmayan",
	} {
		// "Did not shop" after a cart with a time is what the mock may ask about.
		mayAsk := written == "alışveriş yapmayan" || written == "sipariş vermeyen"
		for _, c := range []struct {
			brief  string
			mayAsk bool
		}{
			{written + " müşterilere indirim gönder", false},
			{"İstanbul'daki " + written + " müşterilere indirim gönder", false},
			{cart + " ve " + written + " müşterilere indirim gönder", mayAsk},
			{written + " ve " + cart + " müşterilere indirim gönder", false},
		} {
			got := s.settled(t, s.post(t, c.brief))
			question := c.mayAsk && got.State == "question" &&
				got.Message == "Alışveriş yapmayan ile hangisini kastediyorsunuz?"
			if got.Conditions != nil || !(question || got.State == "not_recognized") {
				t.Errorf("%q: %s %q %+v, want no rule", c.brief, got.State, got.Message, got.Conditions)
			}
		}
	}
}

// Row 41: a total without a time is stored and says that it is of all time.
func TestATotalWithoutATimeIsShownAsOfAllTime(t *testing.T) {
	s := newSite(t, httpapi.LLM{Client: mockllm.New()})
	for _, written := range []string{"en az 3 sipariş veren", "en az 500 TL harcayan"} {
		for _, brief := range []string{
			written + " müşterilere indirim gönder",
			"İstanbul'daki " + written + " müşterilere indirim gönder",
			written + " ve son 30 günde sepetine ürün ekleyen müşterilere indirim gönder",
		} {
			got := s.settled(t, s.post(t, brief))
			if got.State != "ready" || got.Conditions == nil || !slices.ContainsFunc(got.Conditions.Children,
				func(c conditions) bool { return strings.HasPrefix(c.Text, "Tüm zamanlarda ") }) {
				t.Errorf("%q: %s %+v", brief, got.State, got.Conditions)
			}
		}
	}
}

// Row 42: briefs prepared at the same time do not take each other's conditions.
func TestBriefsAtTheSameTimeKeepTheirOwnConditions(t *testing.T) {
	const n = 48
	var arrived atomic.Int32
	all := make(chan struct{}) // closed when every brief is being prepared
	mock := mockllm.New()
	s := newSite(t, httpapi.LLM{Client: client(func(ctx context.Context, r llm.Request) (llm.Response, error) {
		if arrived.Add(1) == n {
			close(all)
		}
		select {
		case <-all:
		case <-ctx.Done():
			return llm.Response{}, ctx.Err()
		case <-time.After(8 * time.Second):
			return llm.Response{}, fmt.Errorf("only %d of %d briefs at the same time", arrived.Load(), n)
		}
		return mock.Respond(ctx, r)
	})})

	briefs, ids := [n]string{}, [n]int64{}
	want := [n][]string{}
	for i := range n {
		city, days := person.Provinces[i], 10+i
		briefs[i] = fmt.Sprintf("%s'da yaşayan ve son %d günde alışveriş yapan müşterilere indirim gönder", city, days)
		want[i] = []string{"Şehir: " + city, fmt.Sprintf("Son %d günde alışveriş yaptı", days)}
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			ids[i] = s.post(t, briefs[i])
		})
	}
	close(start)
	wg.Wait()
	if t.Failed() {
		t.FailNow()
	}

	for i := range n {
		got := s.settled(t, ids[i])
		var texts []string
		if got.Conditions != nil {
			for _, c := range got.Conditions.Children {
				texts = append(texts, c.Text)
			}
		}
		if got.State != "ready" || got.Brief != briefs[i] || !slices.Equal(texts, want[i]) {
			t.Errorf("campaign %d (%q): %s %q, want %q", ids[i], briefs[i], got.State, texts, want[i])
		}
	}
}
