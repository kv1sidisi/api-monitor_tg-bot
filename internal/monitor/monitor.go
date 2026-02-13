package monitor

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/tg"

	"github.com/kvisidisi/api-monitor_tg-bot/internal/config"
	"github.com/kvisidisi/api-monitor_tg-bot/internal/xlink"
)

type Event struct {
	SourceTitle string
	MessageID   int
	Preview     string
	PostLink    string
	XLinks      []string
}

type EventHandler func(ctx context.Context, event Event) error

type Service struct {
	cfg     config.Config
	handler EventHandler
	logger  *slog.Logger

	mu      sync.RWMutex
	sources map[int64]source

	state *stateStore
}

type source struct {
	ChannelID int64
	Title     string
	Username  string
}

type stateStore struct {
	path string
	mu   sync.Mutex
	data map[string]int
}

func NewService(cfg config.Config, handler EventHandler, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		cfg:     cfg,
		handler: handler,
		logger:  logger,
		sources: make(map[int64]source),
		state: &stateStore{
			path: cfg.StatePath,
			data: make(map[string]int),
		},
	}
}

func (s *Service) Run(ctx context.Context) error {
	if err := os.MkdirAll(s.cfg.SessionDir, 0o700); err != nil {
		return fmt.Errorf("create session dir: %w", err)
	}
	if err := s.state.Load(); err != nil {
		return fmt.Errorf("load state: %w", err)
	}

	backoff := time.Second
	for {
		err := s.runOnce(ctx)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}

		s.logger.Error("monitor loop failed, retrying", "err", err, "retry_in", backoff)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}

		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

func (s *Service) runOnce(ctx context.Context) error {
	dispatcher := tg.NewUpdateDispatcher()
	dispatcher.OnNewChannelMessage(func(ctx context.Context, e tg.Entities, update *tg.UpdateNewChannelMessage) error {
		return s.handleNewChannelMessage(ctx, e, update)
	})

	sessionFile := filepath.Join(s.cfg.SessionDir, "session.json")
	client := telegram.NewClient(s.cfg.APIID, s.cfg.APIHash, telegram.Options{
		SessionStorage: &session.FileStorage{Path: sessionFile},
		UpdateHandler:  dispatcher,
	})

	return client.Run(ctx, func(runCtx context.Context) error {
		if err := client.Auth().IfNecessary(runCtx, auth.NewFlow(newInteractiveAuth(), auth.SendCodeOptions{})); err != nil {
			return fmt.Errorf("auth flow: %w", err)
		}

		if err := s.resolveSources(runCtx, client); err != nil {
			return fmt.Errorf("resolve sources: %w", err)
		}

		s.logger.Info("monitor started", "source_count", len(s.snapshotSources()))
		return telegram.RunUntilCanceled(runCtx, client)
	})
}

func (s *Service) resolveSources(ctx context.Context, client *telegram.Client) error {
	resolved := make(map[int64]source, len(s.cfg.SourceChannels))
	for _, item := range s.cfg.SourceChannels {
		result, err := client.API().ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{Username: item})
		if err != nil {
			return fmt.Errorf("resolve %q: %w", item, err)
		}

		var channel *tg.Channel
		for _, chat := range result.Chats {
			if c, ok := chat.(*tg.Channel); ok {
				channel = c
				break
			}
		}
		if channel == nil {
			return fmt.Errorf("%q is not a channel", item)
		}

		username, _ := channel.GetUsername()
		resolved[channel.ID] = source{
			ChannelID: channel.ID,
			Title:     channel.Title,
			Username:  username,
		}
		s.logger.Info("source resolved", "source", item, "title", channel.Title, "channel_id", channel.ID)
	}

	s.mu.Lock()
	s.sources = resolved
	s.mu.Unlock()
	return nil
}

func (s *Service) handleNewChannelMessage(ctx context.Context, entities tg.Entities, update *tg.UpdateNewChannelMessage) error {
	message, ok := update.Message.(*tg.Message)
	if !ok {
		return nil
	}

	peer, ok := message.PeerID.(*tg.PeerChannel)
	if !ok {
		return nil
	}

	source, ok := s.lookupSource(peer.ChannelID)
	if !ok {
		if entityChannel, has := entities.Channels[peer.ChannelID]; has {
			source = sourceFromEntity(entityChannel)
			s.storeSource(source)
			ok = true
		}
	}
	if !ok {
		return nil
	}

	messageText := message.Message
	messageEntities, _ := message.GetEntities()
	xlinks := xlink.Extract(messageText, messageEntities)
	if len(xlinks) == 0 {
		return nil
	}

	if !s.state.TryMark(source.ChannelID, message.ID) {
		return nil
	}

	postLink := buildPostLink(source, message.ID)
	event := Event{
		SourceTitle: source.Title,
		MessageID:   message.ID,
		Preview:     messageText,
		PostLink:    postLink,
		XLinks:      xlinks,
	}

	if err := s.handler(ctx, event); err != nil {
		return fmt.Errorf("handle event: %w", err)
	}

	s.logger.Info("matched post", "channel", source.Title, "message_id", message.ID, "x_links", len(xlinks))
	return nil
}

func sourceFromEntity(channel *tg.Channel) source {
	username, _ := channel.GetUsername()
	return source{
		ChannelID: channel.ID,
		Title:     channel.Title,
		Username:  username,
	}
}

func (s *Service) lookupSource(channelID int64) (source, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	source, ok := s.sources[channelID]
	return source, ok
}

func (s *Service) storeSource(source source) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sources[source.ChannelID] = source
}

func (s *Service) snapshotSources() map[int64]source {
	s.mu.RLock()
	defer s.mu.RUnlock()
	clone := make(map[int64]source, len(s.sources))
	for k, v := range s.sources {
		clone[k] = v
	}
	return clone
}

func buildPostLink(source source, messageID int) string {
	if source.Username != "" {
		return fmt.Sprintf("https://t.me/%s/%d", source.Username, messageID)
	}
	if source.ChannelID > 0 {
		return fmt.Sprintf("https://t.me/c/%d/%d", source.ChannelID, messageID)
	}
	return ""
}

func newInteractiveAuth() auth.UserAuthenticator {
	reader := bufio.NewReader(os.Stdin)
	ask := func(label string) (string, error) {
		fmt.Printf("%s: ", label)
		value, err := reader.ReadString('\n')
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(value), nil
	}

	return &interactiveAuth{
		ask: ask,
		code: auth.CodeAuthenticatorFunc(func(ctx context.Context, sentCode *tg.AuthSentCode) (string, error) {
			return ask("Telegram login code")
		}),
	}
}

type interactiveAuth struct {
	ask  func(label string) (string, error)
	code auth.CodeAuthenticator
}

func (a *interactiveAuth) Phone(ctx context.Context) (string, error) {
	return a.ask("Phone number (+1234567890)")
}

func (a *interactiveAuth) Password(ctx context.Context) (string, error) {
	password, err := a.ask("2FA password (or empty)")
	if err != nil {
		return "", err
	}
	if password == "" {
		return "", auth.ErrPasswordNotProvided
	}
	return password, nil
}

func (a *interactiveAuth) Code(ctx context.Context, sentCode *tg.AuthSentCode) (string, error) {
	return a.code.Code(ctx, sentCode)
}

func (a *interactiveAuth) AcceptTermsOfService(ctx context.Context, tos tg.HelpTermsOfService) error {
	return fmt.Errorf("sign up flow is not supported")
}

func (a *interactiveAuth) SignUp(ctx context.Context) (auth.UserInfo, error) {
	return auth.UserInfo{}, fmt.Errorf("sign up flow is not supported")
}

func (s *stateStore) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	content, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	data := map[string]int{}
	if err := json.Unmarshal(content, &data); err != nil {
		return err
	}
	s.data = data
	return nil
}

func (s *stateStore) TryMark(channelID int64, messageID int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := fmt.Sprintf("%d", channelID)
	last := s.data[key]
	if messageID <= last {
		return false
	}
	s.data[key] = messageID
	if err := s.persistLocked(); err != nil {
		// Keep runtime state even if persisting failed.
		slog.Default().Error("persist state failed", "err", err)
	}
	return true
}

func (s *stateStore) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	payload, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := s.path + ".tmp"
	if err := os.WriteFile(tmpPath, payload, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpPath, s.path)
}
