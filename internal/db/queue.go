package db

// Stubs: the queue of the worker is not written yet.

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// MessageState is where a message stands.
type MessageState string

// Leased is a message one worker holds, with what it sends.
type Leased struct {
	ID                                   int64
	Attempt                              int
	Key, Channel, Address, Subject, Body string
}

// Result is what an attempt ends with.
type Result struct {
	State           MessageState
	Outcome, Reason string
	SentAgo         time.Duration
}

// Queue hands out the messages.
type Queue struct{ pool *pgxpool.Pool }

func NewQueue(pool *pgxpool.Pool) *Queue { return &Queue{pool} }

func (q *Queue) Take(context.Context, string, int) ([]Leased, error) { return nil, nil }

func (q *Queue) Finish(context.Context, Leased, Result) (bool, error) { return false, nil }

// WorkerConfig is AppConfig for the worker.
func WorkerConfig(string) (*pgxpool.Config, error) { return nil, errors.New("not written yet") }
