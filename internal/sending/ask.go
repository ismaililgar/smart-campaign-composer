package sending

// The question to the provider whether a message arrived, asked before one that
// may have is closed. It takes a slot and a place like a message.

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

// noRecordOfIt is what the provider says about a key it has nothing of. Any
// other 404 may be of something in between.
const noRecordOfIt = "no record of the key"

// newAskingClient returns the client of the questions. Go repeats a GET by
// itself on a connection it had kept open, so each has a connection of its own:
// one question is one request.
func newAskingClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:       timeout,
		CheckRedirect: noRedirect,
		Transport:     &http.Transport{Proxy: nil, DialContext: dialToReset, DisableKeepAlives: true},
	}
}

// ask asks once what the provider knows of m and returns what came of it. As in
// post, the reasons are of our own words.
func (s *Sender) ask(m db.Leased) (db.Result, trace) {
	request, err := http.NewRequest(http.MethodGet, s.url+"/"+url.PathEscape(m.Key), nil)
	if err != nil {
		return noAnswer(m, "the question could not be made"), over
	}
	response, err := s.asking.Do(request)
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
	var answer struct{ State, Error string }
	read, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if err == nil && json.Unmarshal(read, &answer) == nil {
		switch {
		case response.StatusCode == http.StatusOK && answer.State == "accepted":
			return db.Result{State: "sent", Outcome: "found"}, over
		case response.StatusCode == http.StatusOK && answer.State == "refused":
			return db.Result{State: "failed", Outcome: "found", Reason: "refused by the provider"}, over
		case response.StatusCode == http.StatusNotFound && answer.Error == noRecordOfIt:
			return db.Result{Outcome: "no_record", Reason: noRecordOfIt}, over
		}
	}
	return noAnswer(m, status), over
}

func noAnswer(m db.Leased, reason string) db.Result {
	log.Printf("message %d, asked about: %s", m.ID, reason)
	return db.Result{Outcome: "no_answer", Reason: reason}
}

// afterQuestion is what the answer to a question makes of the message, by what
// the check before it found, that long ago.
func afterQuestion(r db.Result, d db.Decision, since time.Duration) db.Result {
	switch r.Outcome {
	case "no_record":
		if d.Final.State == "" { // a request may still be on its way
			r.Wait = d.CertainIn
			return r
		}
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
		// Without an end here, a provider that limits every question would keep
		// the message for ever.
		if d.AskLeft-since <= 0 {
			r = givenUp(r)
		}
	}
	return r
}

// givenUp ends a message the provider was asked about for long enough.
func givenUp(r db.Result) db.Result {
	r.State, r.Reason = "uncertain", "not known whether it arrived: "+r.Reason
	return r
}
