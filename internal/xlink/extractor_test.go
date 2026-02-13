package xlink

import (
	"reflect"
	"testing"

	"github.com/gotd/td/tg"
)

func TestExtract_MixedSources(t *testing.T) {
	text := "Look https://x.com/a/status/1 and https://example.com then https://x.com/a/status/1"
	entities := []tg.MessageEntityClass{
		&tg.MessageEntityTextURL{URL: "https://x.com/b/status/2"},
	}

	got := Extract(text, entities)
	want := []string{
		"https://x.com/a/status/1",
		"https://x.com/b/status/2",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected links: got=%v want=%v", got, want)
	}
}

func TestExtract_EntityURLByOffset(t *testing.T) {
	text := "prefix https://x.com/astronomer_zero/status/2022064441714721155 suffix"
	offset := len("prefix ")
	length := len("https://x.com/astronomer_zero/status/2022064441714721155")

	entities := []tg.MessageEntityClass{
		&tg.MessageEntityURL{Offset: offset, Length: length},
	}

	got := Extract(text, entities)
	if len(got) != 1 {
		t.Fatalf("expected one link, got=%v", got)
	}
	if got[0] != "https://x.com/astronomer_zero/status/2022064441714721155" {
		t.Fatalf("unexpected link: %s", got[0])
	}
}

func TestExtract_IgnoresNonX(t *testing.T) {
	text := "https://twitter.com/user/status/1 https://google.com"
	got := Extract(text, nil)
	if len(got) != 0 {
		t.Fatalf("expected no links, got=%v", got)
	}
}
