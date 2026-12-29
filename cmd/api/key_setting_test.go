package main

// A key that can never be sent stops the start.

import (
	"context"
	"errors"
	"log"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/db/dbtest"
)

// The two halves of a key with a control character inside.
const keyHead, keyTail = "sk-ant-SECRETKEY-HEADPART", "TAILPART-SECRETKEY"

var inside = []string{"\n", "\r\n", "\r", "\t", "\x00", "\x7f", "\u0085"}

// namesOnlyTheSetting fails unless err names the key's variable and holds no part
// of the key.
func namesOnlyTheSetting(t *testing.T, what string, err error) {
	t.Helper()
	switch {
	case err == nil || !strings.Contains(err.Error(), "ANTHROPIC_API_KEY"):
		t.Errorf("%s: %v; want an error that names ANTHROPIC_API_KEY", what, err)
	case holdsKey(err.Error()):
		t.Errorf("%s: the error shows the key: %v", what, err)
	}
}

func holdsKey(text string) bool {
	for _, part := range []string{"sk-ant", "SECRETKEY", "HEADPART", "TAILPART"} {
		if strings.Contains(text, part) {
			return true
		}
	}
	return false
}

func TestStartupStopsOnAKeyWithAControlCharacterInside(t *testing.T) {
	for _, control := range inside {
		for name, model := range map[string]string{"": "", " and a wrong model": "a model"} {
			_, err := read(func(env map[string]string) {
				env["ANTHROPIC_API_KEY"], env["ANTHROPIC_MODEL"] = " "+keyHead+control+keyTail+"\n", model
			})
			namesOnlyTheSetting(t, "a key with "+strconv.Quote(control)+" inside"+name, err)
		}
	}
}

// What surrounds the key is cut, so it is no fault.
func TestStartupTakesAKeyWithSpaceAroundIt(t *testing.T) {
	for _, around := range []string{"", " ", "\n", "\r\n", "\r", "\t", "\u0085", " \r\n\t "} {
		for _, key := range []string{apiSecret + around, around + apiSecret, around + apiSecret + around} {
			if _, err := read(func(env map[string]string) { env["ANTHROPIC_API_KEY"] = key }); err != nil {
				t.Errorf("a key with %q around it: %v", around, err)
			}
		}
	}
}

// The process stops before it listens, and its log keeps the key to itself.
func TestLoginOfTheProcessStopsOnAKeyThatCannotBeSent(t *testing.T) {
	dbtest.LockAppRole(t)
	_, getenv := environment(t)
	written := &logBuffer{}
	old := log.Writer()
	log.SetOutput(written)
	t.Cleanup(func() { log.SetOutput(old) })
	for _, control := range inside {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		listened := false
		err := run(ctx, with(getenv, map[string]string{"ANTHROPIC_API_KEY": keyHead + control + keyTail,
			"LLM_BASE_URL": "http://127.0.0.1:9", "SEED_PEOPLE": "false"}), func() (net.Listener, error) {
			listened = true
			return nil, errors.New("the process started and asked for its listener")
		})
		cancel()
		if listened {
			t.Errorf("a key with %q inside: the process asked for its listener", control)
		}
		namesOnlyTheSetting(t, "run with a key with "+strconv.Quote(control)+" inside", err)
	}
	if holdsKey(written.String()) {
		t.Errorf("the log holds the key:\n%s", written)
	}
}
