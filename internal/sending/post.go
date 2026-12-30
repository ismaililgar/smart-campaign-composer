package sending

// The requests to the provider and what the answer to a message means.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"campaign-composer/internal/db"
)

const (
	maxAnswer = 4 << 10  // bytes read of an answer
	maxDrain  = 64 << 10 // bytes thrown away after it, to keep the connection
)

// noRedirect makes an answer that points elsewhere the answer.
func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// newClient returns the client of the provider. One attempt is one request: it
// follows no redirect and uses no proxy.
func newClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:       timeout, // of the whole request, the body of the answer too
		CheckRedirect: noRedirect,
		Transport: &http.Transport{Proxy: nil, DialContext: dialToReset,
			MaxIdleConnsPerHost: 2 * atOnce, IdleConnTimeout: time.Minute},
	}
}

// dialToReset makes a connection that is reset when it is closed. So what a
// request given up has not sent yet is dropped, and does not arrive later.
func dialToReset(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	tcp, ok := conn.(*net.TCPConn)
	if !ok {
		conn.Close()
		return nil, fmt.Errorf("dial %s: not a TCP connection", address)
	}
	if err := tcp.SetLinger(0); err != nil {
		conn.Close()
		return nil, fmt.Errorf("dial %s: %w", address, err)
	}
	return conn, nil
}

// newProbe returns the client that asks whether the provider answers. Every
// question has a connection of its own: an answer on it is from now.
func newProbe() *http.Client {
	return &http.Client{
		Timeout:       probeLimit,
		CheckRedirect: noRedirect,
		Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
	}
}

// providerAnswers asks the provider whether it is ready. The question is no
// message and takes no slot.
func (s *Sender) providerAnswers(ctx context.Context, probe *http.Client) bool {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.readyURL, nil)
	if err != nil {
		log.Print(err)
		return false
	}
	response, err := probe.Do(request)
	if err != nil {
		log.Print(err)
		return false
	}
	response.Body.Close()
	return response.StatusCode == http.StatusOK
}

// trace is what is known of a request after the wait for its answer.
type trace int

const (
	over     trace = iota // answered, or never sent: not on its way
	cut                   // the connection ended: something in between may still hold it
	timedOut              // no answer in time: it may arrive much later
)

// post sends m once and returns what came of it. The reasons are of our own
// words: an answer may quote what it was sent.
func (s *Sender) post(m db.Leased) (result db.Result, left trace) {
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
		return unknown(m, "the request could not be written"), over
	}
	request, err := http.NewRequest(http.MethodPost, s.url, bytes.NewReader(body))
	if err != nil {
		return unknown(m, "the request could not be made"), over
	}
	// Go sends a request again by itself, on a connection it had kept open, only
	// if it can read the body a second time.
	request.GetBody = nil
	request.Header.Set("Content-Type", "application/json")

	response, err := s.client.Do(request)
	if err != nil {
		reason, left := failure(err)
		return unknown(m, reason), left
	}
	defer drain(response)
	// Whatever else the answer says.
	arrived := response.Header.Get("Idempotent-Replayed") == "true"
	defer func() { result.Arrived = arrived }()

	status := fmt.Sprintf("HTTP %d", response.StatusCode)
	switch response.StatusCode {
	case http.StatusOK:
		var answer struct{ State string }
		read, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
		if err != nil || json.Unmarshal(read, &answer) != nil || answer.State != "accepted" {
			return unknown(m, "an answer that does not say accepted"), over
		}
		return db.Result{State: "sent", Outcome: "accepted"}, over
	case http.StatusGone:
		// The provider's own answer for a key that was cancelled: nothing was or
		// will be delivered. Any other 410 is a 4xx like the rest.
		var answer struct{ State string }
		read, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
		if err == nil && json.Unmarshal(read, &answer) == nil && answer.State == "cancelled" {
			return db.Result{State: "skipped", Outcome: "refused", Reason: "no permission"}, over
		}
	case http.StatusTooManyRequests:
		log.Printf("message %d: %s", m.ID, status)
		// The wait is the one of the channel; see Sender.send.
		return db.Result{Outcome: "rate_limited", Reason: status, Wait: retryAfter(response.Header)}, over
	}
	// Another 4xx would be the answer the next time too.
	if response.StatusCode >= 400 && response.StatusCode < 500 {
		return db.Result{State: "failed", Outcome: "refused", Reason: "refused by the provider: " + status}, over
	}
	result = unknown(m, status)
	if response.StatusCode >= 500 {
		result.Outcome = "unavailable" // answered: it is not on its way any more
	}
	return result, over
}

// failure says why a request got no answer, and what is known of it.
func failure(err error) (reason string, left trace) {
	var network net.Error
	if errors.As(err, &network) && network.Timeout() {
		return "no answer in time", timedOut
	}
	var step *net.OpError
	if errors.As(err, &step) && step.Op == "dial" {
		return "no connection", over
	}
	return "no answer", cut
}

// drain ends an answer.
func drain(response *http.Response) {
	io.Copy(io.Discard, io.LimitReader(response.Body, maxDrain))
	response.Body.Close()
}

// afterSend is what the answer to a send makes of the message, by what the
// check before it found, that long ago.
func afterSend(r db.Result, d db.Decision, since time.Duration) db.Result {
	switch {
	case r.Outcome == "rate_limited": // due at once: it is the channel that waits
	case r.State == "failed" && d.MayHaveArrived:
		// An earlier request may have arrived, so this refusal is not the end:
		// due at once, to be cancelled.
		r.State = ""
	case r.State == "":
		// Never past the hour: then it is due, to be closed.
		r.Wait = max(min(growingWait(d.Tries), d.SendLeft-since), 0)
	}
	return r
}

// growingWait is the wait after a send or a cancel that failed for the
// moment, when tries earlier ones did too: 2 s, doubled each time up to 200 s,
// and up to half of it more at random, so that what failed together does not
// come back together.
func growingWait(tries int) time.Duration {
	wait := firstWait
	for range tries {
		if wait >= longestBase {
			break
		}
		wait *= 2
	}
	wait = min(wait, longestBase)
	return min(wait+rand.N(wait/2), db.MaxWait)
}

// unknown is a result that is not final: the message may or may not have
// arrived, and is tried again when its lease ends.
func unknown(m db.Leased, reason string) db.Result {
	log.Printf("message %d: %s", m.ID, reason)
	return db.Result{Outcome: "unknown", Reason: reason}
}

const (
	defaultWait = 5 * time.Second // without a usable Retry-After
	leastWait   = time.Second
)

// retryAfter is how long a 429 says to wait: whole seconds, or a date. A date is
// measured against the Date of the same answer, so that the clock of the worker
// does not matter; without one it is the clock of the worker.
func retryAfter(header http.Header) time.Duration {
	value := header.Get("Retry-After")
	if value != "" && strings.Trim(value, "0123456789") == "" {
		seconds, err := strconv.ParseInt(value, 10, 64)
		// Digits fail only by being too many.
		if err != nil || seconds > int64(db.LongestWait/time.Second) {
			return db.LongestWait
		}
		return max(time.Duration(seconds)*time.Second, leastWait)
	}
	at, err := http.ParseTime(value)
	if err != nil {
		return defaultWait
	}
	from, err := http.ParseTime(header.Get("Date"))
	if err != nil {
		from = time.Now()
	}
	// Sub stops at the longest duration, it does not overflow.
	return max(min(at.Sub(from), db.LongestWait), leastWait)
}
