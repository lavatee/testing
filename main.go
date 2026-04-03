package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
	TelegramToken string
	DatabaseURL   string
	HTTPAddr      string
	TelegramBase  string
}

func loadConfig() (Config, error) {
	cfg := Config{
		TelegramBase: "https://api.telegram.org",
		HTTPAddr:     ":8080",
	}

	cfg.TelegramToken = "7960866796:AAGx0scTlx8-4XMgkyVlJmLWOrNv1WjMpqY"
	cfg.DatabaseURL = "postgres://postgres:lavate@localhost:5432/postgres"
	if v := strings.TrimSpace(os.Getenv("HTTP_ADDR")); v != "" {
		cfg.HTTPAddr = v
	}
	if v := strings.TrimSpace(os.Getenv("TELEGRAM_BASE_URL")); v != "" {
		cfg.TelegramBase = v
	}

	if cfg.TelegramToken == "" {
		return Config{}, errors.New("missing TELEGRAM_BOT_TOKEN")
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("missing DATABASE_URL")
	}
	if _, err := url.ParseRequestURI(cfg.TelegramBase); err != nil {
		return Config{}, fmt.Errorf("invalid TELEGRAM_BASE_URL: %w", err)
	}
	return cfg, nil
}

type TelegramUpdate struct {
	UpdateID          int64            `json:"update_id"`
	Message           *TelegramMessage `json:"message"`
	EditedMessage     *TelegramMessage `json:"edited_message"`
	CallbackQuery     any              `json:"callback_query,omitempty"`
	ChannelPost       *TelegramMessage `json:"channel_post,omitempty"`
	EditedChannelPost *TelegramMessage `json:"edited_channel_post,omitempty"`
}

type TelegramMessage struct {
	MessageID int64               `json:"message_id"`
	Date      int64               `json:"date"`
	Chat      TelegramChat        `json:"chat"`
	Text      string              `json:"text,omitempty"`
	Caption   string              `json:"caption,omitempty"`
	Photo     []TelegramPhotoSize `json:"photo,omitempty"`
}

type TelegramChat struct {
	ID int64 `json:"id"`
}

type TelegramPhotoSize struct {
	FileID string `json:"file_id"`
}

type telegramAPIResponse[T any] struct {
	Ok          bool   `json:"ok"`
	Description string `json:"description"`
	Result      T      `json:"result"`
}

type sendMessageResult struct {
	MessageID int64 `json:"message_id"`
}

type sendPhotoResult struct {
	MessageID int64 `json:"message_id"`
}

type telegramClient struct {
	token string
	base  string
	http  *http.Client
}

func newTelegramClient(token, base string) *telegramClient {
	// Небольшой таймаут на запросы к Telegram API.
	return &telegramClient{
		token: token,
		base:  strings.TrimRight(base, "/"),
		http: &http.Client{
			Timeout: 45 * time.Second,
		},
	}
}

func (c *telegramClient) getUpdates(ctx context.Context, offset int64) ([]TelegramUpdate, error) {
	u := fmt.Sprintf("%s/bot%s/getUpdates", c.base, c.token)
	q := url.Values{}
	q.Set("timeout", "25")
	q.Set("offset", strconv.FormatInt(offset, 10))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var apiResp telegramAPIResponse[[]TelegramUpdate]
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, err
	}
	if !apiResp.Ok {
		if apiResp.Description == "" {
			apiResp.Description = "telegram getUpdates returned ok=false"
		}
		return nil, errors.New(apiResp.Description)
	}
	return apiResp.Result, nil
}

func (c *telegramClient) sendMessage(ctx context.Context, chatID int64, text string) (sendMessageResult, error) {
	u := fmt.Sprintf("%s/bot%s/sendMessage", c.base, c.token)

	body := map[string]any{
		"chat_id": chatID,
		"text":    text,
	}
	b, _ := json.Marshal(body)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(b))
	if err != nil {
		return sendMessageResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return sendMessageResult{}, err
	}
	defer resp.Body.Close()

	var apiResp telegramAPIResponse[sendMessageResult]
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return sendMessageResult{}, err
	}
	if !apiResp.Ok {
		if apiResp.Description == "" {
			apiResp.Description = "telegram sendMessage returned ok=false"
		}
		return sendMessageResult{}, errors.New(apiResp.Description)
	}
	return apiResp.Result, nil
}

func (c *telegramClient) sendPhoto(ctx context.Context, chatID int64, filename string, photoBytes []byte) (sendPhotoResult, error) {
	u := fmt.Sprintf("%s/bot%s/sendPhoto", c.base, c.token)

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)

	_ = w.WriteField("chat_id", strconv.FormatInt(chatID, 10))
	part, err := w.CreateFormFile("photo", filename)
	if err != nil {
		return sendPhotoResult{}, err
	}
	if _, err := io.Copy(part, bytes.NewReader(photoBytes)); err != nil {
		return sendPhotoResult{}, err
	}

	_ = w.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, &buf)
	if err != nil {
		return sendPhotoResult{}, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := c.http.Do(req)
	if err != nil {
		return sendPhotoResult{}, err
	}
	defer resp.Body.Close()

	var apiResp telegramAPIResponse[sendPhotoResult]
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return sendPhotoResult{}, err
	}
	if !apiResp.Ok {
		if apiResp.Description == "" {
			apiResp.Description = "telegram sendPhoto returned ok=false"
		}
		return sendPhotoResult{}, errors.New(apiResp.Description)
	}
	return apiResp.Result, nil
}

type StoredMessage struct {
	ID        int64     `json:"id"`
	ChatID    int64     `json:"chat_id"`
	Text      string    `json:"text"`
	IsRead    bool      `json:"is_read"`
	CreatedAt time.Time `json:"created_at"`
}

type store struct {
	pool *pgxpool.Pool
}

func newStore(ctx context.Context, dbURL string) (*store, error) {
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return nil, err
	}
	return &store{pool: pool}, nil
}

func (s *store) close() {
	if s.pool != nil {
		s.pool.Close()
	}
}

func (s *store) ensureSchema(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `
CREATE TABLE IF NOT EXISTS messages (
	id BIGSERIAL PRIMARY KEY,
	chat_id BIGINT NOT NULL,
	text TEXT NOT NULL,
	is_read BOOLEAN NOT NULL DEFAULT FALSE,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_messages_chat_read
	ON messages(chat_id, is_read);
`)
	return err
}

func (s *store) insertIncoming(ctx context.Context, chatID int64, text string) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO messages(chat_id, text, is_read)
VALUES ($1, $2, FALSE);
`, chatID, text)
	return err
}

func (s *store) fetchUnreadAndMarkRead(ctx context.Context, chatID int64) ([]StoredMessage, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
SELECT id, chat_id, text, created_at
FROM messages
WHERE chat_id = $1 AND is_read = FALSE
ORDER BY id
FOR UPDATE;
`, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	var out []StoredMessage
	for rows.Next() {
		var m StoredMessage
		if err := rows.Scan(&m.ID, &m.ChatID, &m.Text, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.IsRead = false
		ids = append(ids, m.ID)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(ids) == 0 {
		_ = tx.Commit(ctx)
		return out, nil
	}

	_, err = tx.Exec(ctx, `
UPDATE messages
SET is_read = TRUE
WHERE id = ANY($1::bigint[]);
`, ids)
	if err != nil {
		return nil, err
	}
	_ = tx.Commit(ctx)

	for i := range out {
		out[i].IsRead = true
	}
	return out, nil
}

type postMessageReq struct {
	ChatID int64  `json:"chat_id"`
	Text   string `json:"text"`
}

type postPhotoReq struct {
	ChatID int64
	// photo bytes are read from multipart form in handler.
}

type getUnreadReq struct {
	ChatID int64 `json:"chat_id"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{
		"ok":    false,
		"error": msg,
	})
}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	st, err := newStore(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db connection error: %v", err)
	}
	defer st.close()
	if err := st.ensureSchema(ctx); err != nil {
		log.Fatalf("db schema error: %v", err)
	}

	tg := newTelegramClient(cfg.TelegramToken, cfg.TelegramBase)

	// Останов по сигналам.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	// Запускаем poll Telegram в фоне.
	go func() {
		var offset int64 = 0
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			updates, err := tg.getUpdates(ctx, offset)
			if err != nil {
				// При ошибках Telegram API просто делаем паузу и пробуем снова.
				log.Printf("telegram getUpdates error: %v", err)
				time.Sleep(2 * time.Second)
				continue
			}
			if len(updates) == 0 {
				continue
			}

			for _, upd := range updates {
				// offset увеличиваем независимо от того, удалось ли обработать сообщение:
				// так библиотека (long polling) обычно работает корректно.
				if upd.UpdateID >= offset {
					offset = upd.UpdateID + 1
				}

				msg := upd.Message
				if msg == nil {
					msg = upd.EditedMessage
				}
				if msg == nil {
					continue
				}

				text := strings.TrimSpace(msg.Text)
				if text == "" {
					text = strings.TrimSpace(msg.Caption)
				}

				chatID := msg.Chat.ID
				if err := st.insertIncoming(ctx, chatID, text); err != nil {
					// Не останавливаем поллинг из-за одной ошибки записи.
					log.Printf("db insertIncoming error: %v", err)
				}
			}
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/PostMessage", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "use POST")
			return
		}

		var req postMessageReq
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid json body")
			return
		}
		if req.ChatID == 0 {
			writeError(w, http.StatusBadRequest, "chat_id is required")
			return
		}

		ctxReq, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		res, err := tg.sendMessage(ctxReq, req.ChatID, req.Text)
		if err != nil {
			writeError(w, http.StatusBadGateway, "telegram sendMessage failed: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"message_id": res.MessageID,
		})
	})

	mux.HandleFunc("/PostPhoto", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		// multipart can be large; limit in memory, rest spills to disk.
		if err := r.ParseMultipartForm(20 << 20); err != nil {
			writeError(w, http.StatusBadRequest, "invalid multipart form: "+err.Error())
			return
		}

		chatIDStr := r.FormValue("chat_id")
		if chatIDStr == "" {
			writeError(w, http.StatusBadRequest, "chat_id is required")
			return
		}
		chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "chat_id must be int64")
			return
		}

		file, header, err := r.FormFile("photo")
		if err != nil {
			writeError(w, http.StatusBadRequest, "photo file is required (field name: photo)")
			return
		}
		defer file.Close()

		// Читаем целиком в память, чтобы использовать sendPhoto через bytes.
		photoBytes, err := io.ReadAll(io.LimitReader(file, 25<<20))
		if err != nil {
			writeError(w, http.StatusBadRequest, "cannot read photo: "+err.Error())
			return
		}

		ctxReq, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()

		filename := filepath.Base(header.Filename)
		if filename == "" {
			filename = "photo.jpg"
		}
		res, err := tg.sendPhoto(ctxReq, chatID, filename, photoBytes)
		if err != nil {
			writeError(w, http.StatusBadGateway, "telegram sendPhoto failed: "+err.Error())
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"message_id": res.MessageID,
		})
	})

	mux.HandleFunc("/GetUnreadMessages", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		var req getUnreadReq
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid json body")
			return
		}
		if req.ChatID == 0 {
			writeError(w, http.StatusBadRequest, "chat_id is required")
			return
		}

		ctxReq, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		msgs, err := st.fetchUnreadAndMarkRead(ctxReq, req.ChatID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "db error: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"messages": msgs,
		})
	})

	// Минимальный healthcheck.
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "use GET")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext: func(l net.Listener) context.Context {
			return ctx
		},
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- server.ListenAndServe()
	}()

	select {
	case <-sigCh:
		log.Printf("shutdown requested")
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Printf("http server error: %v", err)
		}
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	_ = server.Shutdown(shutdownCtx)
}
