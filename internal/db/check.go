package db

// Stub: the check before a request is not written yet.

import "context"

// Verdict is what the check before a request says.
type Verdict string

const (
	MaySend      Verdict = "may_send"
	NotPermitted Verdict = "not_permitted"
	Unsure       Verdict = "unsure" // not permitted now, but an earlier attempt may have arrived
	LeaseOver    Verdict = "lease_over"
)

func (q *Queue) Check(context.Context, Leased) (Verdict, error) { return "", nil }
