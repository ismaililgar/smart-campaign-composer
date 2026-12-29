package main

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/mockllm"
)

// Row 4, with the code of the process: it stops at once although somebody
// watches a campaign that is being sent.
func TestLoginOfTheProcessStoppedWhileACampaignIsWatched(t *testing.T) {
	dbtest.LockAppRole(t)
	_, getenv := environment(t)
	base, stop := serving(t, getenv, mockllm.New())
	id := post(t, base, everyone)
	body := approvalBody(t, base, id, contentOf(t, base, id, "ready").Version)
	if status, answer := request(t, "POST", fmt.Sprintf("%s/api/campaigns/%d/approval", base, id), body); status != 200 {
		t.Fatalf("approval: %d %s", status, answer)
	}
	client := &http.Client{Timeout: 15 * time.Second}
	response, err := client.Get(fmt.Sprintf("%s/api/campaigns/%d/progress", base, id))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	stream := bufio.NewReader(response.Body)
	if line, err := stream.ReadString('\n'); response.StatusCode != 200 || err != nil || line != "event: progress\n" {
		t.Fatalf("%d, the stream starts with %q %v", response.StatusCode, line, err)
	}
	start := time.Now()
	if err := stop(); err != nil {
		t.Errorf("the process ended with %v", err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("it took %v to stop", took)
	}
	rest, err := io.ReadAll(stream)
	if err != nil {
		t.Errorf("the response did not end: %v", err)
	}
	// The campaign is not over, so the page must not take this for its end.
	if strings.Contains(string(rest), "event: end") {
		t.Errorf("the stream says that the campaign has ended: %s", rest)
	}
}

// Row 9, with the code of the process.
func TestLoginOfTheProcessServesTheMetrics(t *testing.T) {
	dbtest.LockAppRole(t)
	_, getenv := environment(t)
	base, _ := serving(t, getenv, mockllm.New())
	if status, body := request(t, "GET", base+"/metrics", ""); status != 200 ||
		!strings.Contains(body, "\ncampaign_queue_length{channel=\"sms\"} 0\n") {
		t.Errorf("/metrics = %d %.200s", status, body)
	}
}
