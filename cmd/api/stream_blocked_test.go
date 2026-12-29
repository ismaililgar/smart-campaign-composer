package main

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockllm"
)

// flood is the mock for the segment; its texts are as long as allowed, and its
// answer goes on after them and does not end by itself.
type flood struct{}

func (flood) Respond(ctx context.Context, r llm.Request) (llm.Response, error) {
	if r.Output == nil {
		return mockllm.New().Respond(ctx, r)
	}
	longest := strings.Repeat("ş", 4_000)
	r.Piece(`{"sms":"` + longest + `","subject":"` + longest + `","body":"` + longest + `"`)
	for ctx.Err() == nil {
		r.Piece(" ")
		time.Sleep(time.Millisecond)
	}
	return llm.Response{}, ctx.Err()
}

// Row 7: every event has 24 KB, so what a browser that stands still does not
// read soon fills the connection, and the write to it waits.
func TestLoginOfTheProcessStoppedWithAReaderThatStandsStill(t *testing.T) {
	dbtest.LockAppRole(t)
	_, getenv := environment(t)
	base, stop := serving(t, getenv, flood{})
	id := post(t, base, everyone)
	contentOf(t, base, id, "running")
	reader, err := net.Dial("tcp", strings.TrimPrefix(base, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	fmt.Fprintf(reader, "GET /api/campaigns/%d/content HTTP/1.1\r\nHost: x\r\n\r\n", id)
	time.Sleep(time.Second) // by then several MB were written to it

	start := time.Now()
	if err := stop(); err != nil {
		t.Errorf("the process ended with %v", err)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("it took %v to stop", took)
	}
}
