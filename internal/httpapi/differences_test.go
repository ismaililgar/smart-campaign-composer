package httpapi_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/mockllm"
)

// Rows 19-21, on the page: what brief and rule do not share is said of the stored
// rule, whoever made it.
func TestTheCampaignSaysWhereBriefAndRuleDiffer(t *testing.T) {
	t.Parallel()
	s := newSite(t, httpapi.LLM{Client: mockllm.New()})
	rule := func(conditions string) string {
		return `{"version":1,"root":{"connective":"and","children":[` + conditions + `]}}`
	}
	city := func(operator, name string) string {
		return `{"field":"city","operator":"` + operator + `","cities":["` + name + `"]}`
	}
	const everyone, days = `{"version":1,"everyone":true}`, `{"field":"registered","operator":"in_last_days","number":30}`
	const cart = `{"field":"cart_added","operator":"in_last_days","number":30}`
	for name, c := range map[string]struct {
		brief, rule, answers string
		want                 []string
	}{
		"right": {"İzmir'dekilere indirim", rule(city("in", "İzmir")), "", []string{}},
		"everyone although a city is named": {"İzmir'dekilere indirim", everyone, "",
			[]string{"Brief'te geçen İzmir koşullarda yok."}},
		"another city": {"İzmir'dekilere indirim", rule(city("in", "Van")), "",
			[]string{"Brief'te geçen İzmir koşullarda yok.", "Koşullardaki Van brief'te geçmiyor."}},
		"turned round": {"İzmir hariç herkese indirim", rule(city("in", "İzmir")), "",
			[]string{"İzmir için brief ile koşullar ters olabilir: biri bu ili istiyor, öteki dışarıda bırakıyor."}},
		"days": {"yeni kayıt olanlara indirim", rule(days), "",
			[]string{"Koşullardaki 30 günlük süre brief'te geçmiyor."}},
		"days of a chosen option": {"yeni kayıt olanlara indirim", rule(days), `[{"option":1,"text":""}]`, []string{}},
		"a period for two conditions": {"son 30 günde sepete atıp almayanlara", rule(cart + `,{"field":"purchased","operator":"not_in_last_days","number":30}`), "",
			[]string{"Brief süreyi bir kez söylüyor; koşullar onu hem sepete ürün ekleme hem alışveriş yapmama için kullanıyor. " +
				"Bu sürede önce alışveriş yapıp sonra sepetine ürün ekleyenler mesajı almayabilir."}},
		"after the last cart": {"son 30 günde sepete atıp almayanlara", rule(cart + `,{"field":"purchased_after_last_cart","operator":"no"}`), "",
			[]string{"Koşullar son sepete eklemeden sonra alışveriş yapmayanları seçiyor; brief bunu söylemiyor. " +
				"Bu sürede önce alışveriş yapıp sonra sepetine ürün ekleyenler de mesajı alabilir."}},
	} {
		t.Run(name, func(t *testing.T) {
			var id int64
			err := s.owner.QueryRow(context.Background(), `INSERT INTO campaigns (brief, state, rule)
				VALUES ($1, 'ready', $2) RETURNING id`, c.brief, c.rule).Scan(&id)
			if err != nil {
				t.Fatal(err)
			}
			if c.answers != "" {
				s.exec(t, `INSERT INTO clarifications (campaign_id, round, questions, answers, answered_at)
					VALUES ($1, 1, '[{"text":"Hangi süre?","options":["Son 30 gün","Son 90 gün"]}]', $2, now())`, id, c.answers)
			}
			var got struct{ Differences []string }
			s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d", id), "", 200, &got)
			if !reflect.DeepEqual(got.Differences, c.want) {
				t.Errorf("differences %q, want %q", got.Differences, c.want)
			}
		})
	}
}
