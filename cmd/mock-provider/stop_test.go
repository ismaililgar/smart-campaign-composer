package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Row 17: the role was made and the start ended before the database was.
func TestAStartAfterACrashBetweenTheRoleAndTheDatabase(t *testing.T) {
	t.Parallel()
	d := deploy(t)
	if _, err := d.campaigns.Exec(context.Background(), "CREATE ROLE "+d.name); err != nil {
		t.Fatal(err)
	}
	base, _ := d.start(t)
	accepted(t, base, "k")
}

// Rows 14, 17. An answer that is delayed for longer than the stop waits is cut
// off; the message is stored by then.
func TestAStopDuringALongDelayEndsAndKeepsTheMessage(t *testing.T) {
	t.Parallel()
	d := deploy(t)
	d.env["PROVIDER_DELAY_PERCENT"], d.env["PROVIDER_DELAY"] = "100", "30s"
	base, stop := d.start(t)
	go func() {
		// The answer never comes: the connection is cut by the stop.
		response, err := client.Post(base+"/messages", "application/json", strings.NewReader(message("k")))
		if err == nil {
			response.Body.Close()
		}
	}()
	var first string
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		status, body := request(t, http.MethodGet, base+"/messages/k", "")
		if status == 200 {
			first = body
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("not stored: %d %s", status, body)
		}
	}
	start := time.Now()
	stop() // fails the test if run ends with an error
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("the stop took %v", took)
	}

	d.env["PROVIDER_DELAY_PERCENT"] = "0"
	base, _ = d.start(t)
	if again := accepted(t, base, "k"); again != first {
		t.Errorf("after the stop %s, first %s", again, first)
	}
}
