package composer

import (
	"context"
	"errors"

	"campaign-composer/internal/content"
	"campaign-composer/internal/llm"
)

// InvalidContent says what is wrong with the second answer that may not be
// stored.
type InvalidContent struct{ Problems []content.Problem }

func (e *InvalidContent) Error() string { return "the content is invalid" }

// Write asks client for the texts of brief for the channels that are on.
func Write(ctx context.Context, client llm.Client, brief string, on content.Channels) (content.Texts, error) {
	return content.Texts{}, errors.New("not implemented")
}
