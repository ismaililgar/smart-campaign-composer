package main

// A TCP proxy between the app and PostgreSQL that can hold back or cut what goes
// through it. The tests connect without TLS, so the parameters of a statement
// can be read in what the app sends.

import (
	"bytes"
	"io"
	"log"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type proxy struct {
	target   string
	listener net.Listener

	mu    sync.Mutex
	conns []net.Conn
	down  bool // new connections are dropped
	armed *trap
}

// trap catches the next message of the app that holds marker.
type trap struct {
	marker  string
	forward bool // whether the message still goes to the database
	caught  chan *held
}

// held is a connection on which a message was caught. From then on nothing
// passes by itself, and the database side stays open.
type held struct {
	client, server net.Conn
	message        []byte
	answers        chan []byte // what the database sends
}

// proxied puts a proxy between the app of getenv and its database. The owner
// keeps its own way.
func proxied(t *testing.T, getenv func(string) string) (*proxy, func(string) string) {
	t.Helper()
	address, err := url.Parse(getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &proxy{target: address.Host, listener: listener}
	t.Cleanup(func() {
		listener.Close()
		p.cutAll()
	})
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			go p.serve(client)
		}
	}()
	address.Host = listener.Addr().String()
	return p, func(name string) string {
		if name == "DATABASE_URL" {
			return address.String()
		}
		return getenv(name)
	}
}

func (p *proxy) serve(client net.Conn) {
	server, err := net.Dial("tcp", p.target)
	p.mu.Lock()
	if err != nil || p.down {
		p.mu.Unlock()
		client.Close()
		if err == nil {
			server.Close()
		}
		return
	}
	p.conns = append(p.conns, client, server)
	p.mu.Unlock()

	var caught atomic.Pointer[held]
	go func() {
		buffer := make([]byte, 64<<10)
		for {
			n, err := server.Read(buffer)
			if n > 0 {
				if h := caught.Load(); h != nil {
					h.answers <- bytes.Clone(buffer[:n])
				} else {
					client.Write(buffer[:n])
				}
			}
			if err != nil {
				client.Close()
				return
			}
		}
	}()
	buffer := make([]byte, 64<<10)
	for {
		n, err := client.Read(buffer)
		if n > 0 && caught.Load() == nil {
			if tr := p.spring(buffer[:n]); tr != nil {
				h := &held{client, server, bytes.Clone(buffer[:n]), make(chan []byte, 100)}
				caught.Store(h)
				if tr.forward {
					server.Write(h.message)
				}
				tr.caught <- h
			} else {
				server.Write(buffer[:n])
			}
		}
		if err != nil {
			if caught.Load() == nil {
				server.Close()
			}
			return
		}
	}
}

func (p *proxy) spring(message []byte) *trap {
	p.mu.Lock()
	defer p.mu.Unlock()
	tr := p.armed
	if tr == nil || !bytes.Contains(message, []byte(tr.marker)) {
		return nil
	}
	p.armed = nil
	return tr
}

// catch arms the proxy and returns where the caught connection is told.
func (p *proxy) catch(marker string, forward bool) <-chan *held {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.armed = &trap{marker, forward, make(chan *held, 1)}
	return p.armed.caught
}

// cutAll drops every connection.
func (p *proxy) cutAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range p.conns {
		c.Close()
	}
	p.conns = nil
}

// setDown cuts every connection and drops the new ones until it is set up again.
func (p *proxy) setDown(down bool) {
	p.mu.Lock()
	p.down = down
	p.mu.Unlock()
	if down {
		p.cutAll()
	}
}

func wait(t *testing.T, caught <-chan *held) *held {
	t.Helper()
	select {
	case h := <-caught:
		return h
	case <-time.After(10 * time.Second):
		t.Fatal("the message did not pass the proxy")
		return nil
	}
}

// updated waits for the database to answer an UPDATE and returns how many rows
// it changed.
func (h *held) updated(t *testing.T) string {
	t.Helper()
	var all []byte
	deadline := time.After(10 * time.Second)
	for {
		if found := regexp.MustCompile(`UPDATE (\d+)\x00`).FindSubmatch(all); found != nil {
			return string(found[1])
		}
		select {
		case more := <-h.answers:
			all = append(all, more...)
		case <-deadline:
			t.Fatalf("the database did not answer the update: %q", all)
		}
	}
}

// deliver sends the caught message to the database, late or once more.
func (h *held) deliver(t *testing.T) {
	t.Helper()
	if _, err := h.server.Write(h.message); err != nil {
		t.Fatal(err)
	}
}

// logLines is where the log is read from: the only sign that a write failed.
type logLines chan string

func (l logLines) Write(p []byte) (int, error) {
	select {
	case l <- string(p):
	default:
	}
	return len(p), nil
}

func logged(t *testing.T) logLines {
	l := make(logLines, 100)
	log.SetOutput(io.MultiWriter(l, os.Stderr))
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return l
}

func (l logLines) await(t *testing.T, part string) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case line := <-l:
			if strings.Contains(line, part) {
				return
			}
		case <-deadline:
			t.Fatalf("nothing was logged with %q", part)
		}
	}
}
