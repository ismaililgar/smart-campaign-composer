package provider_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/provider"
)

var client = &http.Client{Timeout: 20 * time.Second}

// database returns an empty database of the provider, migrated.
func database(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.New(t)
	if err := provider.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return pool
}

// reopened returns a pool of its own on the database of pool, as another
// process has. change may be nil.
func reopened(t *testing.T, pool *pgxpool.Pool, change func(*pgxpool.Config)) *pgxpool.Pool {
	t.Helper()
	config := pool.Config()
	config.MaxConns = 4
	if change != nil {
		change(config)
	}
	own, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(own.Close)
	return own
}

// serving starts a provider on pool and returns its address.
func serving(t *testing.T, pool *pgxpool.Pool, options provider.Options) string {
	t.Helper()
	server := httptest.NewServer(provider.New(reopened(t, pool, nil), options))
	t.Cleanup(server.Close)
	return server.URL
}

// answer is what the provider answered.
type answer struct {
	status     int
	State      string `json:"state"`
	ID         int64  `json:"id"`
	At         string `json:"at"`
	Reason     string `json:"reason"`
	retryAfter string
}

func exchange(method, address, body string) (answer, error) {
	var a answer
	request, err := http.NewRequest(method, address, strings.NewReader(body))
	if err != nil {
		return a, err
	}
	response, err := client.Do(request)
	if err != nil {
		return a, err
	}
	defer response.Body.Close()
	read, err := io.ReadAll(response.Body)
	if err != nil {
		return a, err
	}
	json.Unmarshal(read, &a) // an answer without JSON keeps the zero values
	a.status, a.retryAfter = response.StatusCode, response.Header.Get("Retry-After")
	return a, nil
}

func text(m provider.Message) string {
	body, _ := json.Marshal(m)
	return string(body)
}

func send(t *testing.T, base string, m provider.Message) answer {
	t.Helper()
	a, err := exchange("POST", base+"/messages", text(m))
	if err != nil {
		t.Fatalf("send %s: %v", m.Key, err)
	}
	return a
}

func state(t *testing.T, base, key string) answer {
	t.Helper()
	a, err := exchange("GET", base+"/messages/"+url.PathEscape(key), "")
	if err != nil {
		t.Fatalf("state of %s: %v", key, err)
	}
	return a
}

func sms(key string) provider.Message {
	return provider.Message{Key: key, Channel: "sms", Address: "+905550000001", Body: "Merhaba"}
}

func email(key string) provider.Message {
	return provider.Message{Key: key, Channel: "email", Address: "a@example.com", Subject: "Konu", Body: "Merhaba"}
}

// records returns the stored messages as "key channel address subject body".
func records(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	var all []string
	err := pool.QueryRow(context.Background(), `SELECT coalesce(array_agg(concat_ws('|', key, channel, address,
		subject, body) ORDER BY key), '{}') FROM messages`).Scan(&all)
	if err != nil {
		t.Fatalf("records: %v", err)
	}
	return all
}

func count(n int) string { return strconv.Itoa(n) }
