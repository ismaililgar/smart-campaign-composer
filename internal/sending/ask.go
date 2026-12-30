package sending

// The cancel of a key at the provider, before a message that may have arrived is
// closed. Its answer says whether it did; one that did not never will. It takes
// a slot and a place like a message.

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"time"

	"campaign-composer/internal/db"
)

// newCancellingClient returns the client of the cancels. A message is not sent
// again after a cancel without an answer, so none goes on a connection that was
// kept open and may be dead.
func newCancellingClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:       timeout,
		CheckRedirect: noRedirect,
		Transport:     &http.Transport{Proxy: nil, DialContext: dialToReset, DisableKeepAlives: true},
	}
}

// cancel tells the provider once never to deliver m, if it has not, and returns
// what came of it. As in post, the reasons are of our own words.
func (s *Sender) cancel(m db.Leased) (db.Result, trace) {
	request, err := http.NewRequest(http.MethodPost, s.url+"/"+url.PathEscape(m.Key)+"/cancel", nil)
	if err != nil {
		return noAnswer(m, "the cancel could not be made"), over
	}
	response, err := s.cancelling.Do(request)
	if err != nil {
		reason, left := failure(err)
		return noAnswer(m, reason), left
	}
	defer drain(response)

	status := fmt.Sprintf("HTTP %d", response.StatusCode)
	if response.StatusCode == http.StatusTooManyRequests {
		log.Printf("message %d: %s", m.ID, status)
		return db.Result{Outcome: "rate_limited", Reason: status, Wait: retryAfter(response.Header)}, over
	}
	var answer struct{ State string }
	read, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if response.StatusCode == http.StatusOK && err == nil && json.Unmarshal(read, &answer) == nil {
		switch answer.State {
		case "accepted":
			return db.Result{State: "sent", Outcome: "found", Arrived: true}, over
		case "refused":
			return db.Result{State: "failed", Outcome: "found", Reason: "refused by the provider", Arrived: true}, over
		case "cancelled":
			return db.Result{Outcome: "no_record", Reason: "cancelled at the provider"}, over
		}
	}
	return noAnswer(m, status), over
}

func noAnswer(m db.Leased, reason string) db.Result {
	log.Printf("message %d, cancel: %s", m.ID, reason)
	return db.Result{Outcome: "no_answer", Reason: reason}
}

// afterCancel is what the answer to a cancel makes of the message, by what the
// check before it found, that long ago.
func afterCancel(r db.Result, d db.Decision, since time.Duration) db.Result {
	switch r.Outcome {
	case "no_record":
		closed := d.Final
		closed.Outcome = r.Outcome
		return closed
	case "no_answer":
		if left := d.AskLeft - since; left > 0 {
			r.Wait = min(growingWait(d.Questions), left)
		} else {
			r = givenUp(r)
		}
	case "rate_limited":
		// No answer either, but it is the channel that waits, not the message.
		// Without an end here, a provider that limits every cancel would keep
		// the message for ever.
		if d.AskLeft-since <= 0 {
			r = givenUp(r)
		}
	}
	return r
}

// givenUp ends a message whose key could not be cancelled for long enough.
func givenUp(r db.Result) db.Result {
	r.State, r.Reason = "uncertain", "not known whether it arrived: "+r.Reason
	return r
}
