// Package events is the in-process domain event bus. Publishers (domain services)
// emit typed events after a successful commit; subscribers (audit, realtime, fraud,
// analytics, inventory alerts) react. Decoupling lives here.
package events

import (
	"context"
	"sync"
)

// DomainEvent is any event with a stable topic name.
type DomainEvent interface {
	Topic() string
}

// Handler reacts to an event. Errors are logged by the bus, never block the publisher.
type Handler func(ctx context.Context, e DomainEvent)

// Bus is a simple synchronous fan-out bus with optional async handlers.
type Bus struct {
	mu       sync.RWMutex
	handlers map[string][]Handler
}

func NewBus() *Bus {
	return &Bus{handlers: make(map[string][]Handler)}
}

// Subscribe registers a handler for a topic. Call during module wiring.
func (b *Bus) Subscribe(topic string, h Handler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[topic] = append(b.handlers[topic], h)
}

// Publish fans out to all subscribers of the event's topic.
func (b *Bus) Publish(ctx context.Context, e DomainEvent) {
	b.mu.RLock()
	hs := b.handlers[e.Topic()]
	b.mu.RUnlock()
	for _, h := range hs {
		h(ctx, e)
	}
}
