package sending

// The request to the provider and what its answer means.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"time"

	"campaign-composer/internal/db"
)

const (
	maxAnswer = 4 << 10  // bytes read of an answer
	maxDrain  = 64 << 10 // bytes thrown away after it, to keep the connection
)

// newClient returns the client of the provider. One attempt is one request: it
// follows no redirect and uses no proxy.
func newClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:       timeout, // of the whole request, the body of the answer too
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     &http.Transport{Proxy: nil, MaxIdleConnsPerHost: 2 * atOnce, IdleConnTimeout: time.Minute},
	}
}

// post sends m once and returns what came of it. The reasons are of our own
// words: an answer may quote what it was sent.
func (s *Sender) post(m db.Leased) db.Result {
	// The key is in the body only: with a header Idempotency-Key, Go repeats a
	// dropped request by itself.
	body, err := json.Marshal(struct {
		Key     string `json:"key"`
		Channel string `json:"channel"`
		Address string `json:"address"`
		Subject string `json:"subject"`
		Body    string `json:"body"`
	}{m.Key, m.Channel, m.Address, m.Subject, m.Body})
	if err != nil {
		return unknown(m, "the request could not be written")
	}
	request, err := http.NewRequest(http.MethodPost, s.url, bytes.NewReader(body))
	if err != nil {
		return unknown(m, "the request could not be made")
	}
	// Go sends a request again by itself, on a connection it had kept open, only
	// if it can read the body a second time.
	request.GetBody = nil
	request.Header.Set("Content-Type", "application/json")

	response, err := s.client.Do(request)
	if err != nil {
		var network net.Error
		if errors.As(err, &network) && network.Timeout() {
			return unknown(m, "no answer in time")
		}
		return unknown(m, "no answer")
	}
	defer func() {
		io.Copy(io.Discard, io.LimitReader(response.Body, maxDrain))
		response.Body.Close()
	}()

	status := fmt.Sprintf("HTTP %d", response.StatusCode)
	switch response.StatusCode {
	case http.StatusOK:
		var answer struct{ State string }
		read, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
		if err != nil || json.Unmarshal(read, &answer) != nil || answer.State != "accepted" {
			return unknown(m, "an answer that does not say accepted")
		}
		return db.Result{State: "sent", Outcome: "accepted"}
	case http.StatusBadRequest, http.StatusConflict, http.StatusUnprocessableEntity:
		return db.Result{State: "failed", Outcome: "refused", Reason: "refused by the provider: " + status}
	case http.StatusTooManyRequests:
		log.Printf("message %d: %s", m.ID, status)
		return db.Result{Outcome: "rate_limited", Reason: status}
	}
	return unknown(m, status)
}

// unknown is a result that is not final: the message may or may not have
// arrived, and is tried again when its lease ends.
func unknown(m db.Leased, reason string) db.Result {
	log.Printf("message %d: %s", m.ID, reason)
	return db.Result{Outcome: "unknown", Reason: reason}
}
