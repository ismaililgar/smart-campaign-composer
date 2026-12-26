package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"campaign-composer/internal/httpapi"
)

type fakeStore struct {
	count int
	err   error
	// hang makes Ping wait until its context ends, like an unreachable server.
	hang bool
}

func (f fakeStore) CountPeople(ctx context.Context) (int, error) {
	if f.hang {
		<-ctx.Done()
		return 0, ctx.Err()
	}
	return f.count, f.err
}

func (f fakeStore) Ping(ctx context.Context) error {
	if f.hang {
		<-ctx.Done()
		return ctx.Err()
	}
	return f.err
}

var static = fstest.MapFS{
	"index.html":    {Data: []byte("<title>app</title>")},
	"assets/app.js": {Data: []byte("console.log(1)")},
}

func get(store httpapi.Store, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	httpapi.New(store, static).ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

var down = fakeStore{err: errors.New("dial tcp 10.0.0.1:5432: connection refused")}

func TestPeopleCount(t *testing.T) {
	rec := get(fakeStore{count: 5000}, "GET", "/api/people/count")
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"count":5000}` {
		t.Fatalf("got %d %q", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("content type %q", got)
	}
}

func TestPeopleCountWithoutDatabase(t *testing.T) {
	rec := get(down, "GET", "/api/people/count")
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "10.0.0.1") {
		t.Fatalf("got %d %q, want 500 without internal details", rec.Code, rec.Body)
	}
}

func TestHealthAndReadiness(t *testing.T) {
	for _, c := range []struct {
		name  string
		store fakeStore
		path  string
		want  int
	}{
		{"healthy", fakeStore{}, "/healthz", 200},
		{"healthy", fakeStore{}, "/readyz", 200},
		{"database down", down, "/healthz", 200},
		{"database down", down, "/readyz", 503},
		{"database hanging", fakeStore{hang: true}, "/healthz", 200},
	} {
		if got := get(c.store, "GET", c.path).Code; got != c.want {
			t.Errorf("%s: %s = %d, want %d", c.name, c.path, got, c.want)
		}
	}
}

func TestReadinessGivesUpOnAHangingDatabase(t *testing.T) {
	start := time.Now()
	rec := get(fakeStore{hang: true}, "GET", "/readyz")
	if rec.Code != 503 || time.Since(start) > 5*time.Second {
		t.Fatalf("got %d after %v", rec.Code, time.Since(start))
	}
}

func TestStaticFilesAndSPAFallback(t *testing.T) {
	for _, c := range []struct {
		method, path string
		status       int
		body         string
	}{
		{"GET", "/", 200, "<title>app</title>"},
		// The standard file server redirects to the directory.
		{"GET", "/index.html", 301, ""},
		{"GET", "/kampanyalar/12", 200, "<title>app</title>"},
		{"GET", "/assets/app.js", 200, "console.log(1)"},
		{"GET", "/assets/missing.js", 404, ""},
		{"GET", "/assets", 404, ""},
		{"GET", "/api", 404, ""},
		{"GET", "/api/", 404, ""},
		{"GET", "/api/unknown", 404, ""},
		{"GET", "/api/people/count/extra", 404, ""},
		{"POST", "/api/unknown", 404, ""},
		{"POST", "/api/people/count", 405, ""},
		{"POST", "/", 405, ""},
	} {
		rec := get(fakeStore{}, c.method, c.path)
		body := rec.Body.String()
		if rec.Code != c.status {
			t.Errorf("%s %s = %d, want %d", c.method, c.path, rec.Code, c.status)
		}
		if c.body != "" && body != c.body {
			t.Errorf("%s %s body = %q, want %q", c.method, c.path, body, c.body)
		}
		if c.status != http.StatusOK && strings.Contains(body, "<title>") {
			t.Errorf("%s %s returned the app page", c.method, c.path)
		}
	}
}

func TestPeopleCountGivesUpOnAHangingDatabase(t *testing.T) {
	start := time.Now()
	rec := get(fakeStore{hang: true}, "GET", "/api/people/count")
	if rec.Code != 500 || time.Since(start) > 10*time.Second {
		t.Fatalf("got %d after %v", rec.Code, time.Since(start))
	}
}

// HTTP: a known resource asked with a method it does not support answers 405
// and lists the supported ones in Allow.
func TestKnownEndpointsRejectOtherMethods(t *testing.T) {
	for _, path := range []string{"/healthz", "/readyz", "/api/people/count"} {
		for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
			rec := get(fakeStore{}, method, path)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s = %d, want 405", method, path, rec.Code)
			}
			if got := rec.Header().Get("Allow"); got != "GET, HEAD" {
				t.Errorf("%s %s: Allow = %q, want %q", method, path, got, "GET, HEAD")
			}
		}
	}
}

func TestUnknownAPIPathsAreNotFoundWithAnyMethod(t *testing.T) {
	for _, path := range []string{"/api", "/api/", "/api/unknown", "/api/people", "/api/people/count/extra"} {
		for _, method := range []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE"} {
			if got := get(fakeStore{}, method, path).Code; got != http.StatusNotFound {
				t.Errorf("%s %s = %d, want 404", method, path, got)
			}
		}
	}
}
