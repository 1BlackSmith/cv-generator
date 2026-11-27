package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/1BlackSmith/cv-generator/internal/config"
	"github.com/1BlackSmith/cv-generator/internal/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrEmailExists        = errors.New("email is already registered")
	ErrEmailNotVerified   = errors.New("email is not verified")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidSession     = errors.New("invalid session")
	ErrInvalidToken       = errors.New("invalid or expired token")
	ErrTooManyMCPTokens   = errors.New("too many active MCP tokens")
)

type User struct {
	ID            string    `json:"id"`
	Email         string    `json:"email"`
	Role          string    `json:"role"`
	EmailVerified bool      `json:"emailVerified"`
	CreatedAt     time.Time `json:"createdAt"`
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
	database        *database.DB
	sessionTTL      time.Duration
	verificationTTL time.Duration
	mcpTokenTTL     time.Duration
}

func New(database *database.DB, settings config.AuthConfig) *Service {
	return &Service{database: database, sessionTTL: settings.SessionTTL, verificationTTL: settings.VerificationTTL, mcpTokenTTL: settings.MCPTokenTTL}
}

func (s *Service) EnsureAdmin(ctx context.Context, email, password string) error {
	if email == "" || password == "" {
		return errors.New("ADMIN_EMAIL and ADMIN_PASSWORD are required")
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	_, err = s.database.Pool.Exec(ctx, `
		INSERT INTO users(email, password_hash, role, email_verified_at) VALUES($1, $2, 'admin', NOW())
		ON CONFLICT(email) DO UPDATE SET password_hash = EXCLUDED.password_hash, role = 'admin', email_verified_at = COALESCE(users.email_verified_at, NOW())`, email, hash)
	if err != nil {
		return fmt.Errorf("ensure admin: %w", err)
	}
	return nil
}

func (s *Service) Register(ctx context.Context, email, password string) (User, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return User{}, err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return User{}, err
	}
	var user User
	err = s.database.Pool.QueryRow(ctx, `
		INSERT INTO users(email, password_hash) VALUES($1, $2)
		RETURNING id::text, email, role, email_verified_at IS NOT NULL, created_at`, email, hash).
		Scan(&user.ID, &user.Email, &user.Role, &user.EmailVerified, &user.CreatedAt)
	if err != nil {
		var databaseError *pgconn.PgError
		if errors.As(err, &databaseError) && databaseError.Code == "23505" {
			return User{}, ErrEmailExists
		}
		return User{}, fmt.Errorf("register user: %w", err)
	}
	return user, nil
}

func (s *Service) Authenticate(ctx context.Context, email, password string) (User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var user User
	var hash string
	var verified bool
	err := s.database.Pool.QueryRow(ctx, `
		SELECT id::text, email, role, email_verified_at IS NOT NULL, created_at, password_hash FROM users WHERE email = $1`, email).
		Scan(&user.ID, &user.Email, &user.Role, &verified, &user.CreatedAt, &hash)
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
	if !verified {
		return User{}, ErrEmailNotVerified
	}
	user.EmailVerified = true
	return user, nil
}

func (s *Service) CreateSession(ctx context.Context, userID string) (string, time.Time, error) {
	if _, err := s.database.Pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= NOW()`); err != nil {
		return "", time.Time{}, fmt.Errorf("clean expired sessions: %w", err)
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, fmt.Errorf("generate session: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	expiresAt := time.Now().UTC().Add(s.sessionTTL)
	_, err := s.database.Pool.Exec(ctx, `
		INSERT INTO sessions(token_hash, user_id, expires_at) VALUES($1, $2, $3)`, hash[:], userID, expiresAt)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("create session: %w", err)
	}
	return token, expiresAt, nil
}

func (s *Service) UserBySession(ctx context.Context, token string) (User, error) {
	if token == "" {
		return User{}, ErrInvalidSession
	}
	hash := sha256.Sum256([]byte(token))
	var user User
	err := s.database.Pool.QueryRow(ctx, `
		SELECT u.id::text, u.email, u.role, u.email_verified_at IS NOT NULL, u.created_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > NOW() AND u.email_verified_at IS NOT NULL`, hash[:]).
		Scan(&user.ID, &user.Email, &user.Role, &user.EmailVerified, &user.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrInvalidSession
		}
		return User{}, fmt.Errorf("read session: %w", err)
	}
	return user, nil
}

func (s *Service) CreateVerificationToken(ctx context.Context, userID string) (string, error) {
	token, hash, err := randomToken("")
	if err != nil {
		return "", err
	}
	_, err = s.database.Pool.Exec(ctx, `
		INSERT INTO email_verification_tokens(user_id, token_hash, expires_at)
		VALUES($1, $2, $3)
		ON CONFLICT(user_id) DO UPDATE SET token_hash = EXCLUDED.token_hash, expires_at = EXCLUDED.expires_at, created_at = NOW()`,
		userID, hash, time.Now().UTC().Add(s.verificationTTL))
	if err != nil {
		return "", fmt.Errorf("create verification token: %w", err)
	}
	return token, nil
}

func (s *Service) UnverifiedUser(ctx context.Context, email string) (User, bool, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var user User
	err := s.database.Pool.QueryRow(ctx, `
		SELECT id::text, email, role, FALSE, created_at FROM users WHERE email = $1 AND email_verified_at IS NULL`, email).
		Scan(&user.ID, &user.Email, &user.Role, &user.EmailVerified, &user.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, fmt.Errorf("find unverified user: %w", err)
	}
	return user, true, nil
}

func (s *Service) VerifyEmail(ctx context.Context, token string) error {
	hash := sha256.Sum256([]byte(token))
	tx, err := s.database.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var userID string
	err = tx.QueryRow(ctx, `DELETE FROM email_verification_tokens WHERE token_hash = $1 AND expires_at > NOW() RETURNING user_id::text`, hash[:]).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidToken
	}
	if err != nil {
		return fmt.Errorf("consume verification token: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET email_verified_at = COALESCE(email_verified_at, NOW()) WHERE id = $1`, userID); err != nil {
		return fmt.Errorf("verify email: %w", err)
	}
	return tx.Commit(ctx)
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
		SELECT u.id::text, u.email, u.role, TRUE, u.created_at, t.id::text
		FROM used_token t JOIN users u ON u.id = t.user_id WHERE u.email_verified_at IS NOT NULL`, hash[:]).
		Scan(&identity.User.ID, &identity.User.Email, &identity.User.Role, &identity.User.EmailVerified, &identity.User.CreatedAt, &identity.TokenID)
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

func normalizeEmail(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value || len(value) > 254 {
		return "", errors.New("invalid email address")
	}
	return value, nil
}

func hashPassword(password string) (string, error) {
	if len(password) < 8 {
		return "", errors.New("password must contain at least 8 characters")
	}
	if len([]byte(password)) > 72 {
		return "", errors.New("password must be shorter than 73 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}
