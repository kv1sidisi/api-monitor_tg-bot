package alert

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

type Sender interface {
	SendMessage(ctx context.Context, chatID int64, text string) error
}

type Event struct {
	SourceTitle string
	MessageID   int
	Preview     string
	PostLink    string
	XLinks      []string
}

type Status struct {
	Active     bool
	MessageID  int
	SentCount  int
	StartedAt  time.Time
	LastError  string
	SourceName string
}

type Service struct {
	sender        Sender
	targetChatID  int64
	signalPrefix  string
	burstInterval time.Duration
	burstMax      int
	logger        *slog.Logger

	mu          sync.Mutex
	cancel      context.CancelFunc
	status      Status
	runSequence int64
}

func NewService(sender Sender, targetChatID int64, prefix string, interval time.Duration, maxMessages int, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		sender:        sender,
		targetChatID:  targetChatID,
		signalPrefix:  prefix,
		burstInterval: interval,
		burstMax:      maxMessages,
		logger:        logger,
	}
}

func (s *Service) StartOrReplace(parent context.Context, event Event) {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	runID := s.runSequence + 1
	s.runSequence = runID
	ctx, cancel := context.WithCancel(parent)
	s.cancel = cancel
	s.status = Status{
		Active:     true,
		MessageID:  event.MessageID,
		SentCount:  0,
		StartedAt:  time.Now().UTC(),
		SourceName: event.SourceTitle,
	}
	s.mu.Unlock()

	go s.runBurst(ctx, runID, event)
}

func (s *Service) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.status.Active = false
}

func (s *Service) Snapshot() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *Service) runBurst(ctx context.Context, runID int64, event Event) {
	payload := formatSignal(s.signalPrefix, event)

	for idx := 0; idx < s.burstMax; idx++ {
		if idx > 0 {
			select {
			case <-ctx.Done():
				s.finish(runID, "")
				return
			case <-time.After(s.burstInterval):
			}
		}

		if err := s.sender.SendMessage(ctx, s.targetChatID, payload); err != nil {
			if ctx.Err() != nil {
				s.finish(runID, "")
				return
			}
			s.logger.Error("burst send failed", "err", err, "message_id", event.MessageID)
			s.finish(runID, err.Error())
			return
		}

		s.incrementSent(runID)
	}

	s.finish(runID, "")
}

func (s *Service) incrementSent(runID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runSequence != runID {
		return
	}
	s.status.SentCount++
}

func (s *Service) finish(runID int64, lastErr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runSequence != runID {
		return
	}
	s.status.Active = false
	s.status.LastError = lastErr
	s.cancel = nil
}

func formatSignal(prefix string, event Event) string {
	links := "none"
	if len(event.XLinks) > 0 {
		links = strings.Join(event.XLinks, "\n")
	}

	builder := strings.Builder{}
	builder.WriteString(fmt.Sprintf("%s: new post in %s\n", prefix, event.SourceTitle))
	builder.WriteString(fmt.Sprintf("message_id: %d\n", event.MessageID))
	builder.WriteString(fmt.Sprintf("text: %s\n", trimPreview(event.Preview)))
	if event.PostLink != "" {
		builder.WriteString(fmt.Sprintf("post: %s\n", event.PostLink))
	}
	builder.WriteString("x_links:\n")
	builder.WriteString(links)
	return builder.String()
}

func trimPreview(value string) string {
	value = strings.TrimSpace(strings.Join(strings.Fields(value), " "))
	if value == "" {
		return "(media/no text)"
	}
	const maxPreview = 180
	if len(value) <= maxPreview {
		return value
	}
	return value[:maxPreview-3] + "..."
}
