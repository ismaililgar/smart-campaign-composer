package chaos

// The network between the workers and the provider. It passes everything on,
// keeps the log of what left the workers, and holds the requests a moment of the
// test needs on their way.

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type kind int

const (
	kill    kind = iota // kept until the worker is dead
	fail503             // answered 503 when released, never passed on
	fail400             // the same with 400
	lateCut             // the worker loses the connection; passed on lateBy later
	lost                // the worker loses the connection; never passed on
)

// lateBy is longer than the first wait before a message is tried again, so that a
// repeat or the cancel of its key is at the provider before the late request.
const lateBy = 16 * time.Second

// trap catches the next count messages of a campaign, or of a worker.
type trap struct {
	kind                    kind
	worker, campaign, count int  // campaign -1: of any; worker counts for kill only
	forward                 bool // of kill: the provider gets it before the worker dies
	release                 chan struct{}
	proxy                   *proxy
	keys                    []string
}

func (t *trap) full() bool {
	t.proxy.mu.Lock()
	defer t.proxy.mu.Unlock()
	return len(t.keys) == t.count
}

func (t *trap) people(s *system) (all []int64) {
	for _, key := range t.keys {
		all = append(all, s.keys[key].person)
	}
	return all
}

// sent is a request that left a worker.
type sent struct {
	key            string
	post           bool
	left, answered time.Time
}

type proxy struct {
	servers []*httptest.Server
	keys    map[string]message

	mu      sync.Mutex
	posts   int
	log     []*sent
	traps   []*trap
	open    map[string]int // requests of a key that are in the network
	idle    map[string]int // the place in the log at which a key was marked
	counted map[kind]int
}

func newProxy(t *testing.T, provider string, workers int) *proxy {
	p := &proxy{open: map[string]int{}, idle: map[string]int{}, counted: map[kind]int{}}
	// A connection for each: one request here is one request at the provider.
	client := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	pass := func(method, path string, body []byte) (*http.Response, []byte, error) {
		request, err := http.NewRequest(method, provider+path, bytes.NewReader(body))
		if err != nil {
			return nil, nil, err
		}
		response, err := client.Do(request)
		if err != nil {
			return nil, nil, err
		}
		defer response.Body.Close()
		read, err := io.ReadAll(response.Body)
		return response, read, err
	}
	var late sync.WaitGroup
	done := make(chan struct{})
	for worker := range workers {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				return
			}
			key, message := strings.CutPrefix(r.URL.Path, "/messages/")
			key, cancel := strings.CutSuffix(key, "/cancel")
			post := r.Method == "POST" && !cancel
			if post {
				var m struct{ Key string }
				_ = json.Unmarshal(body, &m)
				key, message = m.Key, true
			}
			var entry *sent
			var caught *trap
			if message {
				p.mu.Lock()
				entry = &sent{key: key, post: post, left: time.Now()}
				p.log = append(p.log, entry)
				p.open[key]++
				if post {
					p.posts++
					caught = p.catch(worker, key)
				}
				p.mu.Unlock()
				defer func() {
					if caught == nil || caught.kind != lateCut {
						p.arrived(key)
					}
				}()
			}
			answer := func(status int) {
				p.mu.Lock()
				if entry != nil {
					entry.answered = time.Now()
				}
				p.mu.Unlock()
				w.WriteHeader(status)
			}
			if caught != nil {
				switch caught.kind {
				case lateCut:
					late.Go(func() {
						defer p.arrived(key)
						select {
						case <-time.After(lateBy):
						case <-done:
							return
						}
						if _, _, err := pass(r.Method, r.URL.Path, body); err != nil && !strings.Contains(err.Error(), "EOF") {
							t.Logf("a late request: %v", err)
						}
					})
					panic(http.ErrAbortHandler)
				case lost:
					panic(http.ErrAbortHandler)
				case kill:
					if caught.forward {
						_, _, _ = pass(r.Method, r.URL.Path, body)
					}
					<-caught.release
					panic(http.ErrAbortHandler)
				}
				select {
				case <-caught.release:
				case <-done:
				}
				answer(map[kind]int{fail503: 503, fail400: 400}[caught.kind])
				return
			}
			response, read, err := pass(r.Method, r.URL.Path, body)
			if err != nil { // the provider dropped it
				p.mu.Lock()
				if entry != nil {
					entry.answered = time.Now()
				}
				p.mu.Unlock()
				panic(http.ErrAbortHandler)
			}
			for _, name := range []string{"Content-Type", "Retry-After", "Date", "Idempotent-Replayed"} {
				if v := response.Header.Get(name); v != "" {
					w.Header().Set(name, v)
				}
			}
			answer(response.StatusCode)
			w.Write(read)
		}))
		p.servers = append(p.servers, server)
	}
	t.Cleanup(func() {
		close(done)
		late.Wait()
		for _, s := range p.servers {
			s.CloseClientConnections()
			s.Close()
		}
	})
	return p
}

// catch puts a message into the first trap that takes it. p.mu is held.
func (p *proxy) catch(worker int, key string) *trap {
	m, known := p.keys[key]
	for _, t := range p.traps {
		if len(t.keys) == t.count || !known || t.campaign >= 0 && t.campaign != m.at || t.kind == kill && t.worker != worker {
			continue
		}
		t.keys = append(t.keys, key)
		p.counted[t.kind]++
		return t
	}
	return nil
}

func (p *proxy) arm(t trap) *trap {
	p.mu.Lock()
	defer p.mu.Unlock()
	t.proxy, t.release = p, make(chan struct{})
	p.traps = append(p.traps, &t)
	return &t
}

func (p *proxy) arrived(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.open[key]--; p.open[key] == 0 {
		delete(p.open, key)
	}
}

func (p *proxy) seen() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.posts
}

func (p *proxy) inside() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.open)
}

// busy are the messages of which a request is in the network.
func (p *proxy) busy() []int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	ids := []int64{}
	for key := range p.open {
		ids = append(ids, p.keys[key].id)
	}
	return ids
}

// mark notes that nobody holds these messages now.
func (p *proxy) mark(keys []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, key := range keys {
		p.idle[key] = len(p.log)
	}
}

// until waits until n messages have left, or all that can.
func (p *proxy) until(n int, what string, s *system) {
	s.t.Helper()
	s.wait(what, func() bool {
		return p.seen() >= n || s.number(`SELECT count(*) FROM messages WHERE state IN ('queued', 'sending')`) == 0
	})
}
