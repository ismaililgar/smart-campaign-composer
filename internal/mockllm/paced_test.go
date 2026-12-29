package mockllm_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/mockllm"
)

// Row 3: the mock that takes its time ends with its caller, not after its text.
func TestThePacedMockStopsWhenItIsToldTo(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	views := 0
	start := time.Now()
	_, err := composer.Stream(ctx, mockllm.Paced(20*time.Millisecond), "Herkese %30 indirim gönder", func(content.Texts) {
		if views++; views == 4 {
			cancel()
		}
	}, content.Channels{SMS: true, Email: true})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("%v, want it canceled", err)
	}
	if views != 4 {
		t.Errorf("%d views, want none after the end", views)
	}
	if took := time.Since(start); took < 40*time.Millisecond {
		t.Errorf("three pieces took %v, want a pause between them", took)
	}
}
