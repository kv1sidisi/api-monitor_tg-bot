package alert

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type mockSender struct {
	mu    sync.Mutex
	texts []string
}

func (m *mockSender) SendMessage(_ context.Context, _ int64, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.texts = append(m.texts, text)
	return nil
}

func (m *mockSender) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.texts)
}

func TestBurstStop(t *testing.T) {
	sender := &mockSender{}
	svc := NewService(sender, 1, "SIG", 10*time.Millisecond, 120, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	svc.StartOrReplace(ctx, Event{SourceTitle: "A", MessageID: 100, Preview: "text"})
	waitFor(t, time.Second, func() bool { return sender.Count() >= 3 })

	svc.Stop()
	countAfterStop := sender.Count()
	time.Sleep(80 * time.Millisecond)
	countFinal := sender.Count()
	if countFinal > countAfterStop+1 {
		t.Fatalf("expected burst to stop, count grew too much: %d -> %d", countAfterStop, countFinal)
	}
}

func TestBurstOverlapStartsNew(t *testing.T) {
	sender := &mockSender{}
	svc := NewService(sender, 1, "SIG", 15*time.Millisecond, 120, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	svc.StartOrReplace(ctx, Event{SourceTitle: "A", MessageID: 1, Preview: "one"})
	waitFor(t, time.Second, func() bool { return sender.Count() >= 2 })

	svc.StartOrReplace(ctx, Event{SourceTitle: "A", MessageID: 2, Preview: "two"})
	waitFor(t, time.Second, func() bool {
		status := svc.Snapshot()
		return status.MessageID == 2 && status.Active
	})

	status := svc.Snapshot()
	if status.MessageID != 2 {
		t.Fatalf("expected active burst for message 2, got %d", status.MessageID)
	}
	svc.Stop()
}

func waitFor(t *testing.T, timeout time.Duration, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !check() {
		t.Fatal(errors.New("condition not met before timeout"))
	}
}
