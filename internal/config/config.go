package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	APIID               int
	APIHash             string
	BotToken            string
	SecondAccountUserID int64
	SourceChannels      []string
	SessionDir          string
	StatePath           string
	BurstInterval       time.Duration
	BurstMaxMessages    int
	SignalPrefix        string
	LogLevel            string
}

func Load() (Config, error) {
	cfg := Config{
		SessionDir:       envOrDefault("SESSION_DIR", "/data/session"),
		StatePath:        envOrDefault("STATE_PATH", "/data/state.json"),
		SignalPrefix:     envOrDefault("SIGNAL_PREFIX", "SIGNAL"),
		LogLevel:         strings.ToLower(envOrDefault("LOG_LEVEL", "info")),
		BurstMaxMessages: intOrDefault("BURST_MAX_MESSAGES", 120),
	}

	apiID, err := requireInt("API_ID")
	if err != nil {
		return cfg, err
	}
	cfg.APIID = apiID

	cfg.APIHash, err = requireString("API_HASH")
	if err != nil {
		return cfg, err
	}
	cfg.BotToken, err = requireString("BOT_TOKEN")
	if err != nil {
		return cfg, err
	}
	cfg.SecondAccountUserID, err = requireInt64("SECOND_ACCOUNT_USER_ID")
	if err != nil {
		return cfg, err
	}

	rawSources, err := requireString("SOURCE_CHANNELS")
	if err != nil {
		return cfg, err
	}
	cfg.SourceChannels = parseSources(rawSources)
	if len(cfg.SourceChannels) == 0 {
		return cfg, fmt.Errorf("SOURCE_CHANNELS contains no valid entries")
	}

	intervalSeconds := intOrDefault("BURST_INTERVAL_SEC", 1)
	if intervalSeconds <= 0 {
		return cfg, fmt.Errorf("BURST_INTERVAL_SEC must be > 0")
	}
	cfg.BurstInterval = time.Duration(intervalSeconds) * time.Second

	if cfg.BurstMaxMessages <= 0 {
		return cfg, fmt.Errorf("BURST_MAX_MESSAGES must be > 0")
	}

	cfg.SessionDir = filepath.Clean(cfg.SessionDir)
	cfg.StatePath = filepath.Clean(cfg.StatePath)

	return cfg, nil
}

func parseSources(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := map[string]struct{}{}

	for _, part := range parts {
		value := normalizeSource(part)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}

	return out
}

func normalizeSource(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	v = strings.TrimPrefix(v, "https://")
	v = strings.TrimPrefix(v, "http://")
	v = strings.TrimPrefix(v, "t.me/")
	v = strings.TrimPrefix(v, "www.t.me/")
	v = strings.TrimPrefix(v, "@")
	v = strings.Trim(v, "/")
	v = strings.TrimPrefix(v, "s/")
	return v
}

func envOrDefault(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func intOrDefault(name string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func requireString(name string) (string, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return "", fmt.Errorf("missing required env var %s", name)
	}
	return value, nil
}

func requireInt(name string) (int, error) {
	value, err := requireString(name)
	if err != nil {
		return 0, err
	}
	parsed, parseErr := strconv.Atoi(value)
	if parseErr != nil {
		return 0, fmt.Errorf("invalid int for %s: %w", name, parseErr)
	}
	return parsed, nil
}

func requireInt64(name string) (int64, error) {
	value, err := requireString(name)
	if err != nil {
		return 0, err
	}
	parsed, parseErr := strconv.ParseInt(value, 10, 64)
	if parseErr != nil {
		return 0, fmt.Errorf("invalid int64 for %s: %w", name, parseErr)
	}
	return parsed, nil
}
