package sending_test

// A network that can stand still, between the senders and the provider.

import (
	"bytes"
	"net"
	"strings"
	"sync"
	"testing"
)

// relay passes bytes both ways. While it stands still it keeps them all, also
// those of connections their client has given up: what is in the network still
// arrives. It never closes a connection to the provider for its client.
type relay struct {
	url     string
	mu      sync.Mutex
	change  *sync.Cond
	still   bool
	keeping bool // hold what was given up until deliver
	closed  bool
	lanes   []*lane
	conns   []net.Conn
}

// lane is what one connection of a client has sent.
type lane struct {
	sent  []byte   // all of it, as it left the client
	queue [][]byte // not passed on yet
	gone  bool     // its client has given the connection up

	client net.Conn
}

func between(t *testing.T, url string) *relay {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := &relay{url: "http://" + listener.Addr().String()}
	r.change = sync.NewCond(&r.mu)
	t.Cleanup(func() {
		listener.Close()
		r.set(func() { r.closed = true })
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, c := range r.conns {
			c.Close()
		}
	})
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", strings.TrimPrefix(url, "http://"))
			if err != nil {
				client.Close()
				continue
			}
			l := &lane{}
			l.client = client
			r.mu.Lock()
			r.lanes, r.conns = append(r.lanes, l), append(r.conns, client, server)
			r.mu.Unlock()
			go r.read(client, l)
			go r.write(server, l)
			go r.back(server, client)
		}
	}()
	return r
}

func (r *relay) set(change func()) {
	r.mu.Lock()
	change()
	r.mu.Unlock()
	r.change.Broadcast()
}

// stall makes the network stand still until open.
func (r *relay) stall() { r.set(func() { r.still = true }) }
func (r *relay) open()  { r.set(func() { r.still = false }) }

// keep holds what is given up from now on, also after open, until deliver.
func (r *relay) keep()    { r.set(func() { r.keeping = true }) }
func (r *relay) deliver() { r.set(func() { r.keeping = false }) }

// cut ends the connections of the clients, but keeps what they have sent.
func (r *relay) cut() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range r.lanes {
		l.client.Close()
	}
}

// read takes what the client sends, also while the network stands still, and so
// sees it give the connection up.
func (r *relay) read(client net.Conn, l *lane) {
	buffer := make([]byte, 32<<10)
	for {
		n, err := client.Read(buffer)
		r.set(func() {
			if n > 0 {
				l.sent = append(l.sent, buffer[:n]...)
				l.queue = append(l.queue, bytes.Clone(buffer[:n]))
			}
			l.gone = l.gone || err != nil
		})
		if err != nil {
			return
		}
	}
}

func (r *relay) write(server net.Conn, l *lane) {
	for {
		r.mu.Lock()
		for !r.closed && (len(l.queue) == 0 || r.still || l.gone && r.keeping) {
			r.change.Wait()
		}
		if r.closed {
			r.mu.Unlock()
			return
		}
		chunk := l.queue[0]
		l.queue = l.queue[1:]
		r.mu.Unlock()
		server.Write(chunk)
	}
}

// back passes the answers. One for a client that has gone is lost.
func (r *relay) back(server, client net.Conn) {
	buffer := make([]byte, 32<<10)
	for {
		n, err := server.Read(buffer)
		r.mu.Lock()
		for !r.closed && r.still {
			r.change.Wait()
		}
		r.mu.Unlock()
		client.Write(buffer[:n])
		if err != nil {
			client.Close()
			return
		}
	}
}

// left is how often what has left the clients, so far, holds part.
func (r *relay) left(part string) (n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range r.lanes {
		n += bytes.Count(l.sent, []byte(part))
	}
	return n
}

// messagesLeft is how many messages of channel have left the clients.
func (r *relay) messagesLeft(channel string) int { return r.left(`"channel":"` + channel + `"`) }

// abandoned is how many messages of channel are held of connections that were
// given up.
func (r *relay) abandoned(channel string) (n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range r.lanes {
		if l.gone {
			n += bytes.Count(bytes.Join(l.queue, nil), []byte(`"channel":"`+channel+`"`))
		}
	}
	return n
}
