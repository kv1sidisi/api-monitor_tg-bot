package bot

import (
	"context"
	"reflect"
	"testing"
)

type mockStopper struct {
	called int
}

func (m *mockStopper) Stop() {
	m.called++
}

type sentMessage struct {
	chatID int64
	text   string
}

type mockClient struct {
	sent []sentMessage
}

func (m *mockClient) SendMessage(_ context.Context, chatID int64, text string) error {
	m.sent = append(m.sent, sentMessage{chatID: chatID, text: text})
	return nil
}

func (m *mockClient) GetUpdates(_ context.Context, _ int64) ([]Update, int64, error) {
	return nil, 0, nil
}

func TestHandleUpdateUnauthorizedStop(t *testing.T) {
	client := &mockClient{}
	stopper := &mockStopper{}
	control := NewControl(client, 42, stopper, nil)

	update := Update{Message: &Message{
		Text: "/stop",
		Chat: Chat{ID: 1001},
		From: &User{ID: 99},
	}}

	if err := control.handleUpdate(context.Background(), update); err != nil {
		t.Fatalf("handleUpdate returned error: %v", err)
	}
	if stopper.called != 0 {
		t.Fatalf("stopper should not be called for unauthorized user")
	}
	want := []sentMessage{{chatID: 1001, text: "unauthorized"}}
	if !reflect.DeepEqual(client.sent, want) {
		t.Fatalf("unexpected sent messages: got=%v want=%v", client.sent, want)
	}
}

func TestHandleUpdateAuthorizedStop(t *testing.T) {
	client := &mockClient{}
	stopper := &mockStopper{}
	control := NewControl(client, 42, stopper, nil)

	update := Update{Message: &Message{
		Text: "/stop",
		Chat: Chat{ID: 1001},
		From: &User{ID: 42},
	}}

	if err := control.handleUpdate(context.Background(), update); err != nil {
		t.Fatalf("handleUpdate returned error: %v", err)
	}
	if stopper.called != 1 {
		t.Fatalf("expected stopper to be called once, got %d", stopper.called)
	}
	want := []sentMessage{{chatID: 1001, text: "stopped"}}
	if !reflect.DeepEqual(client.sent, want) {
		t.Fatalf("unexpected sent messages: got=%v want=%v", client.sent, want)
	}
}
