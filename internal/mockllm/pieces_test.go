package mockllm_test

import (
	"context"
	"strings"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockllm"
)

// pieced is the mock asked for pieces.
type pieced struct {
	t     *testing.T
	calls *int
}

func (p pieced) Respond(ctx context.Context, r llm.Request) (llm.Response, error) {
	*p.calls++
	var pieces []string
	r.Piece = func(s string) { pieces = append(pieces, s) }
	response, err := mockllm.New().Respond(ctx, r)
	if len(pieces) < 5 {
		p.t.Errorf("%d pieces, want at least 5", len(pieces))
	}
	if got := strings.Join(pieces, ""); got != response.Text {
		p.t.Errorf("the pieces make %q, the answer is %q", got, response.Text)
	}
	return response, err
}

// Row 3.
func TestTheMockGivesItsContentInPieces(t *testing.T) {
	for _, on := range channelChoices {
		calls := 0
		got, err := composer.Write(context.Background(), pieced{t, &calls}, "Herkese %30 indirim gönder", on)
		if err != nil || calls != 1 {
			t.Fatalf("%+v: %d calls, %v", on, calls, err)
		}
		// Without Piece the mock answers as before.
		if want := written(t, "Herkese %30 indirim gönder", on); got != want {
			t.Errorf("%+v: %+v in pieces, %+v without", on, got, want)
		}
	}
}
