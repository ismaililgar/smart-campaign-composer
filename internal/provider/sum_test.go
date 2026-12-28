package provider_test

import (
	"testing"

	"campaign-composer/internal/provider"
)

// Row 16. In binary floating point these five add up to a little more than 100.
func TestRatesThatAddUpToExactly100AreAccepted(t *testing.T) {
	t.Parallel()
	read := func(temporary, permanent, delayed, dropped, limited string) error {
		values := map[string]string{
			"PROVIDER_TEMPORARY_ERROR_PERCENT": temporary,
			"PROVIDER_PERMANENT_ERROR_PERCENT": permanent,
			"PROVIDER_DELAY_PERCENT":           delayed,
			"PROVIDER_DROPPED_PERCENT":         dropped,
			"PROVIDER_RATE_LIMIT_PERCENT":      limited,
		}
		_, err := provider.ReadOptions(func(name string) string { return values[name] })
		return err
	}
	if err := read("19.7", "26.3", "6.7", "26.6", "20.7"); err != nil {
		t.Errorf("100 in all: %v", err)
	}
	if err := read("19.7", "26.3", "6.7", "26.6", "20.8"); err == nil {
		t.Error("100.1 in all is accepted")
	}
}
