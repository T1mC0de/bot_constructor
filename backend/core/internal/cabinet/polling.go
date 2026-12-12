package cabinet

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// RunPolling receives Telegram updates through outbound requests only.
// Run one polling core instance per manager token.
func (s *Server) RunPolling(ctx context.Context) {
	if s.config.TelegramTransport != "polling" || !s.managerReady() {
		slog.Info("Telegram polling awaits manager configuration")
		return
	}
	var group sync.WaitGroup
	group.Add(1)
	go func() {
		defer group.Done()
		s.poll(ctx, s.config.ManagerToken, "manager", s.config.ManagerSecret, s.managerUpdate, []string{"message", "managed_bot"})
	}()
	type worker struct {
		token  string
		cancel context.CancelFunc
	}
	workers := map[string]worker{}
	defer func() {
		for _, worker := range workers {
			worker.cancel()
		}
		group.Wait()
	}()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		rows, err := s.db.QueryContext(ctx, "SELECT id,token,webhook_secret FROM cabinet_bots WHERE telegram_id IS NOT NULL")
		if err == nil {
			seen := map[string]bool{}
			for rows.Next() {
				var id, secret string
				var encrypted []byte
				if err = rows.Scan(&id, &encrypted, &secret); err != nil {
					break
				}
				token, decodeErr := s.unseal(encrypted)
				if decodeErr != nil {
					err = decodeErr
					break
				}
				seen[id] = true
				if old, ok := workers[id]; ok {
					if old.token == token {
						continue
					}
					old.cancel()
				}
				child, cancel := context.WithCancel(ctx)
				workers[id] = worker{token: token, cancel: cancel}
				group.Add(1)
				go func(id, token, secret string) {
					defer group.Done()
					s.poll(child, token, id, secret, s.buyerUpdate, []string{"message"})
				}(id, token, secret)
			}
			if err == nil {
				err = rows.Err()
			}
			rows.Close()
			if err == nil {
				for id, worker := range workers {
					if !seen[id] {
						worker.cancel()
						delete(workers, id)
					}
				}
			}
		}
		if err != nil && ctx.Err() == nil {
			slog.Warn("cannot synchronize Telegram polling workers")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func pausePoll(ctx context.Context) bool {
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
func (s *Server) poll(ctx context.Context, token, source, secret string, handle handler, allowed []string) {
	// Switching transport must retain queued updates.
	for s.telegram(ctx, token, "deleteWebhook", map[string]any{"drop_pending_updates": false}, nil) != nil {
		if !pausePoll(ctx) {
			return
		}
	}
	var offset int64
	for ctx.Err() == nil {
		var updates []json.RawMessage
		err := s.telegram(ctx, token, "getUpdates", map[string]any{"offset": offset, "timeout": 10, "allowed_updates": allowed}, &updates)
		if err != nil {
			if !pausePoll(ctx) {
				return
			}
			continue
		}
		failed := false
		for _, body := range updates {
			if ctx.Err() != nil {
				return
			}
			var envelope struct {
				ID *int64 `json:"update_id"`
			}
			if json.Unmarshal(body, &envelope) != nil || envelope.ID == nil {
				failed = true
				break
			}
			request, err := http.NewRequestWithContext(ctx, "POST", "http://localhost/internal", bytes.NewReader(body))
			if err != nil {
				return
			}
			request.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
			if source != "manager" {
				request.SetPathValue("bot_id", source)
			}
			if err = handle(discardResponse{}, request, User{}); err != nil {
				failed = true
				break
			}
			offset = *envelope.ID + 1
		}
		if failed || len(updates) == 0 {
			if !pausePoll(ctx) {
				return
			}
		}
	}
}

// Polling calls the same transactional handlers as webhook delivery.
type discardResponse struct{}

func (discardResponse) Header() http.Header            { return make(http.Header) }
func (discardResponse) WriteHeader(int)                {}
func (discardResponse) Write(data []byte) (int, error) { return io.Discard.Write(data) }
