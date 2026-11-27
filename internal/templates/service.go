package templates

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/1BlackSmith/cv-generator/internal/database"
	"github.com/1BlackSmith/cv-generator/internal/document"
	"github.com/1BlackSmith/cv-generator/internal/model"
	"github.com/1BlackSmith/cv-generator/internal/storage"
	"github.com/jackc/pgx/v5"
)

var ErrNotFound = errors.New("template not found")
var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-5][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

type Metadata struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Locale    string    `json:"locale"`
	IsDefault bool      `json:"isDefault"`
	CreatedAt time.Time `json:"createdAt"`
}

type cacheEntry struct {
	template  *document.CompiledTemplate
	expiresAt time.Time
}

type Service struct {
	database *database.DB
	storage  *storage.TemplateStore
	renderer *document.Renderer
	cacheMu  sync.RWMutex
	cache    map[string]cacheEntry
}

func New(database *database.DB, store *storage.TemplateStore, renderer *document.Renderer) *Service {
	return &Service{database: database, storage: store, renderer: renderer, cache: make(map[string]cacheEntry)}
}

func (s *Service) BootstrapDefault(ctx context.Context) error {
	key, err := s.storage.Save(ctx, "default.html", s.renderer.DefaultSource())
	if err != nil {
		return err
	}
	_, err = s.database.Pool.Exec(ctx, `
		INSERT INTO templates(name, locale, s3_key, is_default)
		VALUES('Folio Default', 'all', $1, TRUE)
		ON CONFLICT(s3_key) DO UPDATE SET active = TRUE, is_default = TRUE`, key)
	if err != nil {
		return fmt.Errorf("register default template: %w", err)
	}
	return nil
}

func (s *Service) List(ctx context.Context) ([]Metadata, error) {
	rows, err := s.database.Pool.Query(ctx, `
		SELECT id::text, name, locale, is_default, created_at
		FROM templates WHERE active = TRUE ORDER BY is_default DESC, created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list templates: %w", err)
	}
	defer rows.Close()
	result := make([]Metadata, 0)
	for rows.Next() {
		var item Metadata
		if err := rows.Scan(&item.ID, &item.Name, &item.Locale, &item.IsDefault, &item.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Service) Upload(ctx context.Context, name, locale, uploadedBy string, source []byte) (Metadata, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 100 {
		return Metadata{}, errors.New("template name must contain 1-100 characters")
	}
	if locale != "all" && locale != "ru" && locale != "en" {
		return Metadata{}, errors.New("template locale must be all, ru, or en")
	}
	compiled, err := s.renderer.Compile(source)
	if err != nil {
		return Metadata{}, fmt.Errorf("invalid template: %w", err)
	}
	if _, err := s.renderer.RenderCompiled(model.Resume{Name: "Template Preview", Locale: "en"}, compiled); err != nil {
		return Metadata{}, fmt.Errorf("template cannot be rendered: %w", err)
	}
	key, err := s.storage.Save(ctx, "", source)
	if err != nil {
		return Metadata{}, err
	}
	var metadata Metadata
	err = s.database.Pool.QueryRow(ctx, `
		INSERT INTO templates(name, locale, s3_key, uploaded_by) VALUES($1, $2, $3, $4)
		RETURNING id::text, name, locale, is_default, created_at`, name, locale, key, uploadedBy).
		Scan(&metadata.ID, &metadata.Name, &metadata.Locale, &metadata.IsDefault, &metadata.CreatedAt)
	if err != nil {
		_ = s.storage.Delete(ctx, key)
		return Metadata{}, fmt.Errorf("save template metadata: %w", err)
	}
	s.cacheMu.Lock()
	s.cache[metadata.ID] = cacheEntry{template: compiled, expiresAt: time.Now().Add(5 * time.Minute)}
	s.cacheMu.Unlock()
	return metadata, nil
}

func (s *Service) Resolve(ctx context.Context, id string) (*document.CompiledTemplate, error) {
	if id != "" && !uuidPattern.MatchString(id) {
		return nil, ErrNotFound
	}
	if id != "" {
		s.cacheMu.RLock()
		cached, ok := s.cache[id]
		s.cacheMu.RUnlock()
		if ok && time.Now().Before(cached.expiresAt) {
			return cached.template, nil
		}
	}
	query := `SELECT id::text, s3_key FROM templates WHERE active = TRUE AND is_default = TRUE LIMIT 1`
	arguments := []any{}
	if id != "" {
		query = `SELECT id::text, s3_key FROM templates WHERE active = TRUE AND id = $1`
		arguments = append(arguments, id)
	}
	var resolvedID, key string
	if err := s.database.Pool.QueryRow(ctx, query, arguments...).Scan(&resolvedID, &key); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("find template: %w", err)
	}
	source, err := s.storage.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	compiled, err := s.renderer.Compile(source)
	if err != nil {
		return nil, fmt.Errorf("compile stored template: %w", err)
	}
	s.cacheMu.Lock()
	s.cache[resolvedID] = cacheEntry{template: compiled, expiresAt: time.Now().Add(5 * time.Minute)}
	s.cacheMu.Unlock()
	return compiled, nil
}

func (s *Service) Preview(ctx context.Context, id string, resume model.Resume) ([]byte, error) {
	compiled, err := s.Resolve(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.renderer.RenderCompiled(resume, compiled)
}

func (s *Service) Deactivate(ctx context.Context, id string) error {
	if !uuidPattern.MatchString(id) {
		return ErrNotFound
	}
	var key string
	err := s.database.Pool.QueryRow(ctx, `UPDATE templates SET active = FALSE WHERE id = $1 AND is_default = FALSE RETURNING s3_key`, id).Scan(&key)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("deactivate template: %w", err)
	}
	if err := s.storage.Delete(ctx, key); err != nil {
		return fmt.Errorf("delete template object: %w", err)
	}
	s.cacheMu.Lock()
	delete(s.cache, id)
	s.cacheMu.Unlock()
	return nil
}
