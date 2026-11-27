package remotemcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/1BlackSmith/cv-generator/internal/auth"
	"github.com/1BlackSmith/cv-generator/internal/config"
	"github.com/1BlackSmith/cv-generator/internal/mcptools"
	"github.com/1BlackSmith/cv-generator/internal/model"
	"github.com/1BlackSmith/cv-generator/internal/parser"
	"github.com/1BlackSmith/cv-generator/internal/ratelimit"
	"github.com/1BlackSmith/cv-generator/internal/service"
	"github.com/1BlackSmith/cv-generator/internal/templates"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const maxRequestBody = 8 << 20
const maxContentSize = 2 << 20

type identityKey struct{}

type generateInput struct {
	Content    string        `json:"content,omitempty" jsonschema:"Unprocessed resume text or Markdown with section headings"`
	Photo      string        `json:"photo,omitempty" jsonschema:"PNG, JPEG, or WebP data URI"`
	Locale     string        `json:"locale,omitempty" jsonschema:"Template language: ru or en; inferred when omitted"`
	CV         *model.Resume `json:"cv,omitempty" jsonschema:"Optional structured resume data"`
	TemplateID string        `json:"templateId,omitempty" jsonschema:"Selected template ID from list_templates. Omit to use the default template"`
}

type generateOutput struct {
	URL         string `json:"url" jsonschema:"Temporary preview URL"`
	PreviewURL  string `json:"previewUrl"`
	DownloadURL string `json:"downloadUrl"`
	ExpiresAt   string `json:"expiresAt" jsonschema:"ISO timestamp when links expire"`
}

type Handler struct {
	auth      *auth.Service
	transport http.Handler
	limiter   *ratelimit.Limiter
	rate      config.RateLimitConfig
	logger    *slog.Logger
}

func New(authService *auth.Service, generator *service.Generator, catalog *templates.Service, rate config.RateLimitConfig, logger *slog.Logger) http.Handler {
	limiter := ratelimit.New(20000)
	server := mcp.NewServer(&mcp.Implementation{Name: "folio-cv", Version: "v2.1.0"}, &mcp.ServerOptions{GetSessionID: func() string { return "" }})
	handler := &Handler{auth: authService, limiter: limiter, rate: rate, logger: logger}
	mcptools.AddListTemplates(server, catalog.List)
	mcp.AddTool(server, &mcp.Tool{
		Name: "generate_cv", Description: "Generate an A4 CV PDF from inline text or structured data and return temporary links.",
	}, handler.generate(generator))
	handler.transport = mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, Logger: logger,
	})
	return handler
}

func (h *Handler) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	ip := ratelimit.ClientIP(request)
	if request.Method != http.MethodPost {
		h.transport.ServeHTTP(response, request)
		return
	}
	request.Body = http.MaxBytesReader(response, request.Body, maxRequestBody)
	if allowed, retry := h.limiter.Allow("ip:"+ip, h.rate.MCPPerMinute*2, time.Minute); !allowed {
		ratelimit.Reject(response, retry)
		return
	}
	bearer := strings.TrimSpace(request.Header.Get("Authorization"))
	token, found := strings.CutPrefix(bearer, "Bearer ")
	if !found || token == "" {
		if allowed, retry := h.limiter.Allow("invalid:"+ip, 30, time.Minute); !allowed {
			ratelimit.Reject(response, retry)
			return
		}
		response.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(response, "missing bearer token", http.StatusUnauthorized)
		return
	}
	identity, err := h.auth.UserByMCPToken(request.Context(), token)
	if err != nil {
		if allowed, retry := h.limiter.Allow("invalid:"+ip, 30, time.Minute); !allowed {
			ratelimit.Reject(response, retry)
			return
		}
		response.Header().Set("WWW-Authenticate", "Bearer error=\"invalid_token\"")
		http.Error(response, "invalid bearer token", http.StatusUnauthorized)
		return
	}
	if allowed, retry := h.limiter.Allow("transport:"+identity.TokenID, h.rate.MCPPerMinute, time.Minute); !allowed {
		ratelimit.Reject(response, retry)
		return
	}
	ctx := context.WithValue(request.Context(), identityKey{}, identity)
	h.transport.ServeHTTP(response, request.WithContext(ctx))
}

func (h *Handler) generate(generator *service.Generator) func(context.Context, *mcp.CallToolRequest, generateInput) (*mcp.CallToolResult, generateOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, input generateInput) (*mcp.CallToolResult, generateOutput, error) {
		identity, ok := ctx.Value(identityKey{}).(auth.MCPIdentity)
		if !ok {
			return nil, generateOutput{}, errors.New("MCP identity is missing")
		}
		if allowed, retry := h.limiter.Allow("tool:"+identity.User.ID, h.rate.MCPToolsPerMinute, time.Minute); !allowed {
			return nil, generateOutput{}, fmt.Errorf("rate limit exceeded; retry in %s", retry.Round(time.Second))
		}
		resume, err := resolveResume(input)
		if err != nil {
			return nil, generateOutput{}, err
		}
		stored, err := generator.GenerateWithTemplate(ctx, resume, input.TemplateID)
		if err != nil {
			return nil, generateOutput{}, err
		}
		result := generateOutput{URL: stored.URL, PreviewURL: stored.PreviewURL, DownloadURL: stored.DownloadURL, ExpiresAt: stored.ExpiresAt}
		text := fmt.Sprintf("CV is available for 24 hours:\nPreview: %s\nDownload: %s\nExpires at: %s", stored.PreviewURL, stored.DownloadURL, stored.ExpiresAt)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, result, nil
	}
}

func resolveResume(input generateInput) (model.Resume, error) {
	if input.Locale != "" && input.Locale != "ru" && input.Locale != "en" {
		return model.Resume{}, errors.New("locale must be ru or en")
	}
	var resume model.Resume
	if input.CV != nil {
		resume = *input.CV
		if input.Locale != "" {
			resume.Locale = input.Locale
		}
	} else {
		if len(input.Content) > maxContentSize {
			return model.Resume{}, errors.New("resume content must be smaller than 2 MB")
		}
		parsed, err := parser.Parse(input.Content, input.Locale)
		if err != nil {
			return model.Resume{}, err
		}
		resume = parsed
	}
	if strings.TrimSpace(resume.Name) == "" {
		return model.Resume{}, errors.New("candidate name is required")
	}
	photo := input.Photo
	if photo == "" {
		photo = resume.Photo
	}
	if photo != "" {
		if !strings.HasPrefix(photo, "data:image/") {
			return model.Resume{}, errors.New("remote MCP accepts photos only as data URIs")
		}
		loaded, err := parser.LoadPhoto(photo)
		if err != nil {
			return model.Resume{}, err
		}
		resume.Photo = loaded
	}
	return resume, nil
}
