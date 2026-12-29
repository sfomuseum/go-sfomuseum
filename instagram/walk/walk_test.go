package walk

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestWalkMediaWithCallbackCancel(t *testing.T) {

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	data := `{"photos":[{"path":"a.jpg"},{"path":"b.jpg"},{"path":"c.jpg"}]}`

	opts := &WalkWithCallbackOptions{
		Callback: func(ctx context.Context, body []byte) error {
			return nil
		},
	}

	done := make(chan error, 1)

	go func() {
		done <- WalkMediaWithCallback(ctx, opts, strings.NewReader(data))
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Expected nil error on canceled walk, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("WalkMediaWithCallback did not return after context cancellation")
	}
}

func TestWalkMediaWithCallbackError(t *testing.T) {

	ctx := context.Background()
	data := `{"photos":[{"path":"a.jpg"},{"path":"b.jpg"},{"path":"c.jpg"}]}`
	sentinel := errors.New("callback failed")

	opts := &WalkWithCallbackOptions{
		Callback: func(ctx context.Context, body []byte) error {
			return sentinel
		},
	}

	done := make(chan error, 1)

	go func() {
		done <- WalkMediaWithCallback(ctx, opts, strings.NewReader(data))
	}()

	select {
	case err := <-done:
		if !errors.Is(err, sentinel) {
			t.Fatalf("Expected error %v, got %v", sentinel, err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("WalkMediaWithCallback deadlocked on callback error")
	}
}

func TestWalkMediaWithCallbackInvalidJSON(t *testing.T) {

	ctx := context.Background()

	opts := &WalkWithCallbackOptions{
		Callback: func(ctx context.Context, body []byte) error {
			return nil
		},
	}

	err := WalkMediaWithCallback(ctx, opts, strings.NewReader("{invalid"))

	if err == nil {
		t.Fatal("Expected error for invalid JSON, got nil")
	}
}
