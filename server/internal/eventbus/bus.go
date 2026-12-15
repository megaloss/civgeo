package eventbus

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Event represents a domain event published after a state mutation commits.
type Event struct {
	Type       string
	ParentH3   string
	Payload    map[string]any
	OccurredAt time.Time
}

// Handler consumes an event. Errors are logged by the bus without aborting callers.
type Handler func(ctx context.Context, event Event) error

// Bus abstracts domain event publication and subscription so transports can evolve.
type Bus interface {
	Publish(ctx context.Context, event Event)
	Subscribe(eventType string, handler Handler)
}

// InMemoryBus is a thread-safe in-process EventBus implementation.
type InMemoryBus struct {
	mu       sync.RWMutex
	handlers map[string][]Handler
	logger   *slog.Logger
}

// NewInMemoryBus creates an InMemoryBus.
func NewInMemoryBus(logger *slog.Logger) *InMemoryBus {
	if logger == nil {
		logger = slog.Default()
	}
	return &InMemoryBus{
		handlers: make(map[string][]Handler),
		logger:   logger,
	}
}

// Subscribe registers a handler for a specific eventType or "*" for all events.
func (b *InMemoryBus) Subscribe(eventType string, handler Handler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[eventType] = append(b.handlers[eventType], handler)
}

// Publish dispatches an event synchronously to matching subscribers, logging any handler error.
func (b *InMemoryBus) Publish(ctx context.Context, event Event) {
	if event.OccurredAt.IsZero() {
		event.OccurredAt = time.Now().UTC()
	}

	b.mu.RLock()
	specific := append([]Handler(nil), b.handlers[event.Type]...)
	wildcard := append([]Handler(nil), b.handlers["*"]...)
	b.mu.RUnlock()

	for _, h := range specific {
		if err := h(ctx, event); err != nil {
			b.logger.Error("eventbus handler error", "event_type", event.Type, "err", err)
		}
	}
	for _, h := range wildcard {
		if err := h(ctx, event); err != nil {
			b.logger.Error("eventbus wildcard handler error", "event_type", event.Type, "err", err)
		}
	}
}
