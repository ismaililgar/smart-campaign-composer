package provider_test

import (
	"net/http/httptest"
	"testing"

	"campaign-composer/internal/provider"
)

// Row 17.
func TestReadyzFollowsTheDatabaseAndHealthzDoesNot(t *testing.T) {
	t.Parallel()
	own := reopened(t, database(t), nil)
	server := httptest.NewServer(provider.New(own, provider.Options{}))
	t.Cleanup(server.Close)

	check := func(path string, want int) {
		t.Helper()
		if a, err := exchange("GET", server.URL+path, ""); err != nil || a.status != want {
			t.Errorf("%s: %d %v, want %d", path, a.status, err, want)
		}
	}
	check("/healthz", 200)
	check("/readyz", 200)
	own.Close()
	check("/healthz", 200)
	check("/readyz", 503)
	check("/messages/k", 503)
}
