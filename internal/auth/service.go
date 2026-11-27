package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/1BlackSmith/cv-generator/internal/config"
	"github.com/1BlackSmith/cv-generator/internal/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrNicknameExists     = errors.New("nickname is already registered")
	ErrInvalidNickname    = errors.New("invalid nickname")
	ErrInvalidPassword    = errors.New("password must contain 8 to 72 bytes")
	ErrInvalidCredentials = errors.New("invalid nickname or password")
	ErrInvalidSession     = errors.New("invalid session")
	ErrInvalidToken       = errors.New("invalid or expired token")
	ErrTooManyMCPTokens   = errors.New("too many active MCP tokens")
)

var nicknamePattern = regexp.MustCompile(`^[a-zа-яё0-9][a-zа-яё0-9._-]{0,39}$`)

type User struct {
	ID        string    `json:"id"`
	Nickname  string    `json:"nickname"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

type Session struct {
	Token     string
	ExpiresAt time.Time
}

type MCPToken struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	CreatedAt  time.Time  `json:"createdAt"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
}

type MCPIdentity struct {
	User    User
	TokenID string
}

type Service struct {
	database    *database.DB
	sessionTTL  time.Duration
	mcpTokenTTL time.Duration
}

func New(database *database.DB, settings config.AuthConfig) *Service {
	return &Service{database: database, sessionTTL: settings.SessionTTL, mcpTokenTTL: settings.MCPTokenTTL}
}

func (s *Service) EnsureAdmin(ctx context.Context, nickname, password string) error {
	if password == "" {
		return errors.New("ADMIN_PASSWORD is required")
	}
	if nickname == "" {
		var count int
		err := s.database.Pool.QueryRow(ctx, `
			SELECT count(*), COALESCE(min(nickname), 'admin') FROM users WHERE role = 'admin'`).Scan(&count, &nickname)
		if err != nil {
			return fmt.Errorf("find existing admin: %w", err)
		}
		if count > 1 {
			return errors.New("ADMIN_NICK is required when there are multiple admin accounts")
		}
	}
	nickname, err := normalizeNickname(nickname)
	if err != nil {
		return fmt.Errorf("ADMIN_NICK: %w", err)
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	command, err := s.database.Pool.Exec(ctx, `
		INSERT INTO users(nickname, password_hash, role) VALUES($1, $2, 'admin')
		ON CONFLICT(nickname) DO UPDATE SET password_hash = EXCLUDED.password_hash WHERE users.role = 'admin'`, nickname, hash)
	if err != nil {
		return fmt.Errorf("ensure admin: %w", err)
	}
	if command.RowsAffected() == 0 {
		return errors.New("ADMIN_NICK is already used by a non-admin account")
	}
	return nil
}

func (s *Service) Register(ctx context.Context, nickname, password string) (User, Session, error) {
	nickname, err := normalizeNickname(nickname)
	if err != nil {
		return User{}, Session{}, err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return User{}, Session{}, err
	}
	tx, err := s.database.Pool.Begin(ctx)
	if err != nil {
		return User{}, Session{}, fmt.Errorf("begin registration: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var user User
	err = tx.QueryRow(ctx, `
		INSERT INTO users(nickname, password_hash) VALUES($1, $2)
		RETURNING id::text, nickname, role, created_at`, nickname, hash).
		Scan(&user.ID, &user.Nickname, &user.Role, &user.CreatedAt)
	if err != nil {
		var databaseError *pgconn.PgError
		if errors.As(err, &databaseError) && databaseError.ConstraintName == "users_nickname_key" {
			return User{}, Session{}, ErrNicknameExists
		}
		return User{}, Session{}, fmt.Errorf("register user: %w", err)
	}
	session, err := s.createSession(ctx, tx, user.ID)
	if err != nil {
		return User{}, Session{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, Session{}, fmt.Errorf("commit registration: %w", err)
	}
	return user, session, nil
}

func (s *Service) Authenticate(ctx context.Context, nickname, password string) (User, error) {
	nickname, err := normalizeNickname(nickname)
	if err != nil {
		return User{}, ErrInvalidCredentials
	}
	var user User
	var hash string
	err = s.database.Pool.QueryRow(ctx, `
		SELECT id::text, nickname, role, created_at, password_hash FROM users WHERE nickname = $1`, nickname).
		Scan(&user.ID, &user.Nickname, &user.Role, &user.CreatedAt, &hash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			_ = bcrypt.CompareHashAndPassword([]byte(`$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy`), []byte(password))
			return User{}, ErrInvalidCredentials
		}
		return User{}, fmt.Errorf("find user: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return User{}, ErrInvalidCredentials
	}
	return user, nil
}

func (s *Service) CreateSession(ctx context.Context, userID string) (Session, error) {
	return s.createSession(ctx, s.database.Pool, userID)
}

type sessionWriter interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func (s *Service) createSession(ctx context.Context, writer sessionWriter, userID string) (Session, error) {
	if _, err := writer.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= NOW()`); err != nil {
		return Session{}, fmt.Errorf("clean expired sessions: %w", err)
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return Session{}, fmt.Errorf("generate session: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	expiresAt := time.Now().UTC().Add(s.sessionTTL)
	_, err := writer.Exec(ctx, `
		INSERT INTO sessions(token_hash, user_id, expires_at) VALUES($1, $2, $3)`, hash[:], userID, expiresAt)
	if err != nil {
		return Session{}, fmt.Errorf("create session: %w", err)
	}
	return Session{Token: token, ExpiresAt: expiresAt}, nil
}

func (s *Service) UserBySession(ctx context.Context, token string) (User, error) {
	if token == "" {
		return User{}, ErrInvalidSession
	}
	hash := sha256.Sum256([]byte(token))
	var user User
	err := s.database.Pool.QueryRow(ctx, `
		SELECT u.id::text, u.nickname, u.role, u.created_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > NOW()`, hash[:]).
		Scan(&user.ID, &user.Nickname, &user.Role, &user.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrInvalidSession
		}
		return User{}, fmt.Errorf("read session: %w", err)
	}
	return user, nil
}

func (s *Service) ListMCPTokens(ctx context.Context, userID string) ([]MCPToken, error) {
	rows, err := s.database.Pool.Query(ctx, `
		SELECT id::text, name, token_prefix, created_at, expires_at, last_used_at
		FROM mcp_tokens WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > NOW() ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list MCP tokens: %w", err)
	}
	defer rows.Close()
	result := make([]MCPToken, 0)
	for rows.Next() {
		var item MCPToken
		if err := rows.Scan(&item.ID, &item.Name, &item.Prefix, &item.CreatedAt, &item.ExpiresAt, &item.LastUsedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Service) CreateMCPToken(ctx context.Context, userID, name string) (MCPToken, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 80 {
		return MCPToken{}, "", errors.New("token name must contain 1-80 characters")
	}
	var count int
	if err := s.database.Pool.QueryRow(ctx, `SELECT count(*) FROM mcp_tokens WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > NOW()`, userID).Scan(&count); err != nil {
		return MCPToken{}, "", err
	}
	if count >= 5 {
		return MCPToken{}, "", ErrTooManyMCPTokens
	}
	token, hash, err := randomToken("folio_mcp_")
	if err != nil {
		return MCPToken{}, "", err
	}
	prefix := token[:min(len(token), 18)]
	var item MCPToken
	err = s.database.Pool.QueryRow(ctx, `
		INSERT INTO mcp_tokens(user_id, name, token_hash, token_prefix, expires_at) VALUES($1, $2, $3, $4, $5)
		RETURNING id::text, name, token_prefix, created_at, expires_at, last_used_at`,
		userID, name, hash, prefix, time.Now().UTC().Add(s.mcpTokenTTL)).
		Scan(&item.ID, &item.Name, &item.Prefix, &item.CreatedAt, &item.ExpiresAt, &item.LastUsedAt)
	if err != nil {
		return MCPToken{}, "", fmt.Errorf("create MCP token: %w", err)
	}
	return item, token, nil
}

func (s *Service) RevokeMCPToken(ctx context.Context, userID, tokenID string) error {
	command, err := s.database.Pool.Exec(ctx, `UPDATE mcp_tokens SET revoked_at = NOW() WHERE id::text = $1 AND user_id = $2 AND revoked_at IS NULL`, tokenID, userID)
	if err != nil {
		return err
	}
	if command.RowsAffected() == 0 {
		return ErrInvalidToken
	}
	return nil
}

func (s *Service) UserByMCPToken(ctx context.Context, token string) (MCPIdentity, error) {
	if !strings.HasPrefix(token, "folio_mcp_") || len(token) < 40 {
		return MCPIdentity{}, ErrInvalidToken
	}
	hash := sha256.Sum256([]byte(token))
	var identity MCPIdentity
	err := s.database.Pool.QueryRow(ctx, `
		WITH used_token AS (
			UPDATE mcp_tokens SET last_used_at = NOW()
			WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > NOW()
			RETURNING id, user_id
		)
		SELECT u.id::text, u.nickname, u.role, u.created_at, t.id::text
		FROM used_token t JOIN users u ON u.id = t.user_id`, hash[:]).
		Scan(&identity.User.ID, &identity.User.Nickname, &identity.User.Role, &identity.User.CreatedAt, &identity.TokenID)
	if errors.Is(err, pgx.ErrNoRows) {
		return MCPIdentity{}, ErrInvalidToken
	}
	if err != nil {
		return MCPIdentity{}, fmt.Errorf("authenticate MCP token: %w", err)
	}
	return identity, nil
}

func randomToken(prefix string) (string, []byte, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, fmt.Errorf("generate token: %w", err)
	}
	token := prefix + base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	return token, hash[:], nil
}

func (s *Service) DeleteSession(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	hash := sha256.Sum256([]byte(token))
	_, err := s.database.Pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hash[:])
	return err
}

func normalizeNickname(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if !nicknamePattern.MatchString(value) {
		return "", ErrInvalidNickname
	}
	return value, nil
}

func hashPassword(password string) (string, error) {
	if len(password) < 8 || len(password) > 72 {
		return "", ErrInvalidPassword
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}
