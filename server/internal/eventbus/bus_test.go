package eventbus

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
)

func TestInMemoryBusPubSubAndIsolation(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	bus := NewInMemoryBus(logger)

	var specificCount, wildcardCount int
	bus.Subscribe("FindingClaimed", func(_ context.Context, ev Event) error {
		return errors.New("simulated downstream failure")
	})
	bus.Subscribe("FindingClaimed", func(_ context.Context, ev Event) error {
		specificCount++
		if ev.ParentH3 != "871968b65ffffff" {
			t.Fatalf("unexpected parent_h3: %s", ev.ParentH3)
		}
		return nil
	})
	bus.Subscribe("*", func(_ context.Context, ev Event) error {
		wildcardCount++
		return nil
	})

	bus.Publish(context.Background(), Event{
		Type:     "FindingClaimed",
		ParentH3: "871968b65ffffff",
		Payload:  map[string]any{"id": "abc"},
	})

	if specificCount != 1 {
		t.Fatalf("expected specific subscriber to be called once, got %d", specificCount)
	}
	if wildcardCount != 1 {
		t.Fatalf("expected wildcard subscriber to be called once, got %d", wildcardCount)
	}
}
