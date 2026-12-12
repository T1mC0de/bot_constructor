// Package cabinet implements the authenticated, owner-scoped v2 seller API.
package cabinet

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
	"unicode/utf8"
)

type Config struct {
	CabinetURL                                              string
	TelegramTransport                                       string
	ManagerToken, ManagerUsername, ManagerSecret, PublicURL string
	EncryptionKey                                           []byte
	SMTPAddress, SMTPUsername, SMTPPassword, SMTPFrom       string
}
type Server struct {
	db       *sql.DB
	config   Config
	http     *http.Client
	sendCode func(context.Context, string, string, string) error
}
type User struct {
	ID         string `json:"id"`
	Email      string `json:"email"`
	Name       string `json:"name"`
	TelegramID int64  `json:"telegram_id"`
}
type Bot struct {
	NotifyNewOrders bool      `json:"notify_new_orders"`
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Status          string    `json:"status"`
	Username        string    `json:"username"`
	TelegramID      int64     `json:"telegram_id"`
	CreatedAt       time.Time `json:"created_at"`
	Revision        int64     `json:"revision"`
}
type handler func(http.ResponseWriter, *http.Request, User) error
type failure struct {
	status  int
	message string
}

func (f failure) Error() string     { return f.message }
func bad(message string) error      { return failure{400, message} }
func conflict(message string) error { return failure{409, message} }
func unavailable() error {
	return failure{503, "сервис не настроен или временно недоступен"}
}

func New(db *sql.DB, config Config) *Server {
	s := &Server{db: db, config: config, http: &http.Client{Timeout: 15 * time.Second}}
	s.sendCode = s.mailCode
	return s
}
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	routes := []struct {
		pattern string
		call    handler
		public  bool
	}{
		{"POST /api/v2/auth/challenges", s.challenge, true},
		{"POST /api/v2/auth/sessions", s.verify, true},
		{"DELETE /api/v2/auth/session", s.logout, false},
		{"GET /api/v2/me", s.profile, false}, {"PATCH /api/v2/me", s.profile, false},
		{"POST /api/v2/me/telegram-link", s.telegramLink, false},
		{"GET /api/v2/templates", s.templates, false},
		{"GET /api/v2/bots", s.bots, false}, {"POST /api/v2/bots", s.bots, false},
		{"GET /api/v2/bots/{bot_id}", s.bot, false}, {"PATCH /api/v2/bots/{bot_id}", s.bot, false},
		{"DELETE /api/v2/bots/{bot_id}", s.bot, false},
		{"GET /api/v2/bots/{bot_id}/survey", s.survey, false},
		{"PUT /api/v2/bots/{bot_id}/survey", s.survey, false},
		{"GET /api/v2/bots/{bot_id}/connection", s.connection, false},
		{"POST /api/v2/bots/{bot_id}/connection", s.connection, false},
		{"POST /api/v2/bots/{bot_id}/publish", s.lifecycle, false},
		{"POST /api/v2/bots/{bot_id}/pause", s.lifecycle, false},
		{"GET /api/v2/bots/{bot_id}/share", s.share, false},
		{"GET /api/v2/bots/{bot_id}/orders", s.orders, false},
		{"GET /api/v2/bots/{bot_id}/orders/{order_id}", s.order, false},
		{"PATCH /api/v2/bots/{bot_id}/orders/{order_id}/status", s.order, false},
		{"GET /api/v2/bots/{bot_id}/statistics", s.statistics, false},
		{"POST /api/v2/telegram/manager/webhook", s.managerUpdate, true},
		{"POST /api/v2/telegram/bots/{bot_id}/webhook", s.buyerUpdate, true},
	}
	for _, route := range routes {
		call, public := route.call, route.public
		mux.HandleFunc(route.pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			var user User
			var err error
			if !public {
				user, err = s.authenticate(r)
			}
			if err == nil {
				err = call(w, r, user)
			}
			if err != nil {
				status, message := 500, "внутренняя ошибка сервера"
				var f failure
				if errors.As(err, &f) {
					status, message = f.status, f.message
				}
				if errors.Is(err, sql.ErrNoRows) {
					status, message = 404, "ресурс не найден"
				}
				respond(w, status, map[string]string{"error": message})
			}
		})
	}
	return mux
}
func respond(w http.ResponseWriter, status int, value any) error {
	if status == 204 {
		w.WriteHeader(status)
		return nil
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(value)
}
func decode(w http.ResponseWriter, r *http.Request, value any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(value); err != nil {
		return bad("некорректный JSON")
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return bad("ожидается один JSON объект")
	}
	return nil
}
func secret() string {
	data := make([]byte, 32)
	if _, err := rand.Read(data); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(data)
}
func digest(value string) string { d := sha256.Sum256([]byte(value)); return hex.EncodeToString(d[:]) }
func bearer(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}
func (s *Server) authenticate(r *http.Request) (User, error) {
	var u User
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		return u, failure{401, "нужна авторизация"}
	}
	err := s.db.QueryRowContext(r.Context(), `SELECT u.id,u.email,u.name,COALESCE(u.telegram_id,0)
 FROM cabinet_users u JOIN cabinet_sessions s ON s.user_id=u.id WHERE s.digest=$1 AND s.expires_at>now()`, digest(bearer(r))).Scan(&u.ID, &u.Email, &u.Name, &u.TelegramID)
	if errors.Is(err, sql.ErrNoRows) {
		return u, failure{401, "сессия истекла"}
	}
	return u, err
}
func (s *Server) challenge(w http.ResponseWriter, r *http.Request, _ User) error {
	var in struct {
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	if len([]rune(in.Name)) > 100 {
		return bad("имя должно содержать не больше 100 символов")
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	address, err := mail.ParseAddress(in.Email)
	if err != nil || address.Address != in.Email || len(in.Email) > 254 {
		return bad("некорректный email")
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Database lock makes throttles consistent across processes.
	if _, err = tx.ExecContext(r.Context(), "SELECT pg_advisory_xact_lock(940001)"); err != nil {
		return err
	}
	var count int
	if err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM cabinet_challenges WHERE
 (email=$1 AND created_at>now()-interval '60 seconds') OR (ip=$2 AND created_at>now()-interval '1 hour')`, in.Email, ip).Scan(&count); err != nil {
		return err
	}
	var recent bool
	if err = tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM cabinet_challenges WHERE email=$1 AND created_at>now()-interval '60 seconds')", in.Email).Scan(&recent); err != nil {
		return err
	}
	if count >= 20 || recent {
		return failure{429, "повторите позже"}
	}
	number, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", number.Int64())
	id, expires := secret(), time.Now().UTC().Add(10*time.Minute)
	if _, err = tx.ExecContext(r.Context(), `INSERT INTO cabinet_challenges(id,email,digest,expires_at,ip) VALUES($1,$2,$3,$4,$5)`, id, in.Email, digest(id+code), expires, ip); err != nil {
		return err
	}
	var savedName string
	if err = tx.QueryRowContext(r.Context(), "SELECT name FROM cabinet_users WHERE email=$1", in.Email).Scan(&savedName); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if savedName != "" {
		in.Name = savedName
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if err = s.sendCode(r.Context(), in.Email, code, in.Name); err != nil {
		return unavailable()
	}
	return respond(w, 202, map[string]any{"challenge_id": id, "expires_at": expires})
}
func (s *Server) verify(w http.ResponseWriter, r *http.Request, _ User) error {
	var in struct {
		ChallengeID string `json:"challenge_id"`
		Code        string `json:"code"`
		Intent      string `json:"intent"`
		Name        string `json:"name"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if in.Intent != "" && in.Intent != "login" && in.Intent != "register" {
		return bad("выберите вход или регистрацию")
	}
	in.Name = strings.TrimSpace(in.Name)
	if len([]rune(in.Name)) > 100 || (in.Intent == "register" && in.Name == "") {
		return bad("введите имя от 1 до 100 символов")
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var email, expected string
	var attempts int
	var expires time.Time
	err = tx.QueryRowContext(r.Context(), "SELECT email,digest,attempts,expires_at FROM cabinet_challenges WHERE id=$1 FOR UPDATE", in.ChallengeID).Scan(&email, &expected, &attempts, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return failure{401, "код недействителен"}
	}
	if err != nil {
		return err
	}
	if attempts >= 5 || time.Now().After(expires) {
		return failure{401, "код недействителен"}
	}
	if digest(in.ChallengeID+in.Code) != expected {
		if _, err = tx.ExecContext(r.Context(), "UPDATE cabinet_challenges SET attempts=attempts+1 WHERE id=$1", in.ChallengeID); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		return failure{401, "код недействителен"}
	}
	// Serialize registration for this verified email without exposing account existence before verification.
	if _, err = tx.ExecContext(r.Context(), "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", email); err != nil {
		return err
	}
	var exists bool
	if err = tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM cabinet_users WHERE email=$1)", email).Scan(&exists); err != nil {
		return err
	}
	if in.Intent == "login" && !exists {
		return failure{404, "аккаунт не найден. Выберите регистрацию и укажите имя"}
	}
	if in.Intent == "register" && exists {
		return conflict("аккаунт уже существует. Выберите вход")
	}
	var u User
	err = tx.QueryRowContext(r.Context(), `INSERT INTO cabinet_users(id,email,name) VALUES($1,$2,$3) ON CONFLICT(email) DO UPDATE SET email=EXCLUDED.email RETURNING id,email,name,COALESCE(telegram_id,0)`, secret(), email, in.Name).Scan(&u.ID, &u.Email, &u.Name, &u.TelegramID)
	if err != nil {
		return err
	}
	token, valid := secret(), time.Now().UTC().Add(7*24*time.Hour)
	if _, err = tx.ExecContext(r.Context(), "INSERT INTO cabinet_sessions(digest,user_id,expires_at) VALUES($1,$2,$3)", digest(token), u.ID, valid); err != nil {
		return err
	}
	if _, err = tx.ExecContext(r.Context(), "DELETE FROM cabinet_challenges WHERE id=$1", in.ChallengeID); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return respond(w, 201, map[string]any{"access_token": token, "expires_at": valid, "user": u})
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request, _ User) error {
	_, err := s.db.ExecContext(r.Context(), "DELETE FROM cabinet_sessions WHERE digest=$1", digest(bearer(r)))
	if err != nil {
		return err
	}
	return respond(w, 204, nil)
}
func (s *Server) profile(w http.ResponseWriter, r *http.Request, u User) error {
	if r.Method == "PATCH" {
		var in struct {
			Name string `json:"name"`
		}
		if err := decode(w, r, &in); err != nil {
			return err
		}
		if utf8.RuneCountInString(in.Name) > 100 {
			return bad("имя длиннее 100 символов")
		}
		if _, err := s.db.ExecContext(r.Context(), "UPDATE cabinet_users SET name=$2 WHERE id=$1", u.ID, in.Name); err != nil {
			return err
		}
		u.Name = in.Name
	}
	return respond(w, 200, u)
}
func (s *Server) mailCode(_ context.Context, email, code, name string) error {
	c := s.config
	if c.SMTPAddress == "" || c.SMTPFrom == "" {
		return unavailable()
	}
	host, _, err := net.SplitHostPort(c.SMTPAddress)
	if err != nil {
		return err
	}
	var auth smtp.Auth
	if c.SMTPUsername != "" {
		auth = smtp.PlainAuth("", c.SMTPUsername, c.SMTPPassword, host)
	}
	conn, err := net.DialTimeout("tcp", c.SMTPAddress, 10*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(15 * time.Second))
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err = client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	} else if c.SMTPUsername != "" {
		return errors.New("SMTP TLS required for authentication")
	}
	if auth != nil {
		if err = client.Auth(auth); err != nil {
			return err
		}
	}
	if err = client.Mail(c.SMTPFrom); err != nil {
		return err
	}
	if err = client.Rcpt(email); err != nil {
		return err
	}
	data, err := client.Data()
	if err != nil {
		return err
	}
	message, err := confirmationEmail(c.SMTPFrom, email, code, name)
	if err != nil {
		return err
	}
	_, err = data.Write(message)
	if err != nil {
		return err
	}
	if err = data.Close(); err != nil {
		return err
	}
	return client.Quit()
}
func (s *Server) seal(token string) ([]byte, error) {
	block, err := aes.NewCipher(s.config.EncryptionKey)
	if err != nil {
		return nil, unavailable()
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, []byte(token), nil), nil
}
func (s *Server) unseal(value []byte) (string, error) {
	block, err := aes.NewCipher(s.config.EncryptionKey)
	if err != nil {
		return "", unavailable()
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(value) < gcm.NonceSize() {
		return "", errors.New("invalid encrypted token")
	}
	plain, err := gcm.Open(nil, value[:gcm.NonceSize()], value[gcm.NonceSize():], nil)
	return string(plain), err
}
