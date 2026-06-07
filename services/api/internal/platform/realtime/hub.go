// Package realtime is the WebSocket fan-out hub for the Command Center. It is a
// pure event subscriber: it listens to the domain event bus and pushes every event
// to all connected operators. No module knows the hub exists.
package realtime

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/atlas-commerce/api/internal/platform/events"
)

// Message is the envelope sent over the wire (mirrors the admin RealtimeEvent type).
type Message struct {
	Topic   string `json:"topic"`
	Payload any    `json:"payload"`
	At      string `json:"at"`
}

type client struct {
	send chan []byte
}

// Hub maintains the set of connected clients and broadcasts messages to them.
type Hub struct {
	mu         sync.RWMutex
	clients    map[*client]struct{}
	register   chan *client
	unregister chan *client
	broadcast  chan []byte
	now        func() time.Time
}

func NewHub(now func() time.Time) *Hub {
	return &Hub{
		clients:    make(map[*client]struct{}),
		register:   make(chan *client),
		unregister: make(chan *client),
		broadcast:  make(chan []byte, 256),
		now:        now,
	}
}

// Run owns the client set; it is the single goroutine mutating it (no locks on the
// hot path). Stops when ctx is cancelled.
func (h *Hub) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case c := <-h.register:
			h.clients[c] = struct{}{}
		case c := <-h.unregister:
			if _, ok := h.clients[c]; ok {
				delete(h.clients, c)
				close(c.send)
			}
		case msg := <-h.broadcast:
			for c := range h.clients {
				select {
				case c.send <- msg:
				default:
					// Slow consumer: drop it rather than block the whole hub.
					delete(h.clients, c)
					close(c.send)
				}
			}
		}
	}
}

// Subscribe wires the hub to the domain event bus for the given topics.
func (h *Hub) Subscribe(bus *events.Bus, topics ...string) {
	for _, topic := range topics {
		bus.Subscribe(topic, func(_ context.Context, e events.DomainEvent) {
			msg := Message{Topic: e.Topic(), Payload: e, At: h.now().UTC().Format(time.RFC3339)}
			if b, err := json.Marshal(msg); err == nil {
				select {
				case h.broadcast <- b:
				default: // broadcast buffer full; drop to protect the publisher
				}
			}
		})
	}
}
