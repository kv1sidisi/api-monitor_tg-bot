package monitor

import (
	"path/filepath"
	"testing"
)

func TestStateStoreDedup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	store := &stateStore{path: path, data: map[string]int{}}
	if err := store.Load(); err != nil {
		t.Fatalf("load failed: %v", err)
	}

	if !store.TryMark(10, 1) {
		t.Fatal("first message should be processed")
	}
	if store.TryMark(10, 1) {
		t.Fatal("duplicate message should not be processed")
	}
	if store.TryMark(10, 0) {
		t.Fatal("older message should not be processed")
	}
	if !store.TryMark(10, 2) {
		t.Fatal("newer message should be processed")
	}

	reloaded := &stateStore{path: path, data: map[string]int{}}
	if err := reloaded.Load(); err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if reloaded.TryMark(10, 1) {
		t.Fatal("state should persist between restarts")
	}
}

func TestBuildPostLink(t *testing.T) {
	public := buildPostLink(source{Username: "telegram", ChannelID: 123}, 77)
	if public != "https://t.me/telegram/77" {
		t.Fatalf("unexpected public link: %s", public)
	}

	private := buildPostLink(source{ChannelID: 1234567890}, 77)
	if private != "https://t.me/c/1234567890/77" {
		t.Fatalf("unexpected private link: %s", private)
	}
}
