package xlink

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/gotd/td/tg"
)

var urlRegex = regexp.MustCompile(`(?i)\bhttps?://[^\s<>()\[\]{}"']+`)

// Extract returns unique x.com URLs found in text and entities.
func Extract(text string, entities []tg.MessageEntityClass) []string {
	candidates := make([]string, 0, len(entities)+2)

	for _, entity := range entities {
		switch e := entity.(type) {
		case *tg.MessageEntityTextURL:
			candidates = append(candidates, e.URL)
		case *tg.MessageEntityURL:
			if piece := utf16Slice(text, e.Offset, e.Length); piece != "" {
				candidates = append(candidates, piece)
			}
		}
	}

	candidates = append(candidates, urlRegex.FindAllString(text, -1)...)
	return normalizeX(candidates)
}

func normalizeX(candidates []string) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(candidates))

	for _, raw := range candidates {
		u, ok := parseURL(raw)
		if !ok {
			continue
		}
		host := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
		if host != "x.com" {
			continue
		}

		normalized := strings.TrimRight(u.String(), ".,;:!?)}]>")
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		result = append(result, normalized)
	}

	sort.Strings(result)
	return result
}

func parseURL(raw string) (*url.URL, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, false
	}
	if parsed.Scheme == "" {
		return nil, false
	}
	return parsed, true
}

// utf16Slice slices string using UTF-16 code unit offsets used in Telegram entities.
func utf16Slice(input string, offset, length int) string {
	if offset < 0 || length <= 0 {
		return ""
	}

	units := utf16.Encode([]rune(input))
	if offset >= len(units) {
		return ""
	}
	end := offset + length
	if end > len(units) {
		end = len(units)
	}
	if end <= offset {
		return ""
	}
	selected := utf16.Decode(units[offset:end])
	buf := make([]byte, 0, len(selected)*utf8.UTFMax)
	for _, r := range selected {
		buf = utf8.AppendRune(buf, r)
	}
	return string(buf)
}
