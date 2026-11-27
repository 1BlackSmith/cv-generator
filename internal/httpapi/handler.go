package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/1BlackSmith/cv-generator/internal/auth"
	"github.com/1BlackSmith/cv-generator/internal/captcha"
	"github.com/1BlackSmith/cv-generator/internal/config"
	"github.com/1BlackSmith/cv-generator/internal/email"
	"github.com/1BlackSmith/cv-generator/internal/model"
	"github.com/1BlackSmith/cv-generator/internal/ratelimit"
	"github.com/1BlackSmith/cv-generator/internal/service"
	"github.com/1BlackSmith/cv-generator/internal/templates"
)

const maxRequestBody = 8 << 20

type Handler struct {
	generator    *service.Generator
	logger       *slog.Logger
	distDir      string
	auth         *auth.Service
	templates    *templates.Service
	captcha      *captcha.Verifier
	email        *email.Sender
	limiter      *ratelimit.Limiter
	rateSettings config.RateLimitConfig
	cookieSecure bool
}

func NewHandler(generator *service.Generator, authService *auth.Service, templateService *templates.Service, captchaVerifier *captcha.Verifier, emailSender *email.Sender, mcpHandler http.Handler, rateSettings config.RateLimitConfig, logger *slog.Logger, distDir string, cookieSecure bool) http.Handler {
	handler := &Handler{
		generator: generator, auth: authService, templates: templateService, captcha: captchaVerifier, email: emailSender,
		limiter: ratelimit.New(20000), rateSettings: rateSettings, logger: logger, distDir: distDir, cookieSecure: cookieSecure,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", handler.health)
	mux.HandleFunc("GET /api/config/public", handler.publicConfig)
	mux.HandleFunc("POST /api/auth/register", handler.limitIP("register", rateSettings.AuthPer15Minutes, 15*time.Minute, handler.register))
	mux.HandleFunc("POST /api/auth/login", handler.limitIP("login", rateSettings.AuthPer15Minutes, 15*time.Minute, handler.login))
	mux.HandleFunc("POST /api/auth/email-verification/resend", handler.limitIP("resend", 10, time.Hour, handler.resendVerification))
	mux.HandleFunc("POST /api/auth/email-verification/confirm", handler.limitIP("verify", 20, 15*time.Minute, handler.confirmEmail))
	mux.HandleFunc("POST /api/auth/logout", handler.logout)
	mux.HandleFunc("GET /api/auth/me", handler.me)
	mux.HandleFunc("GET /api/mcp-tokens", handler.requireUser(handler.listMCPTokens))
	mux.HandleFunc("POST /api/mcp-tokens", handler.requireUser(handler.createMCPToken))
	mux.HandleFunc("DELETE /api/mcp-tokens/{id}", handler.requireUser(handler.revokeMCPToken))
	mux.HandleFunc("GET /api/templates", handler.requireUser(handler.listTemplates))
	mux.HandleFunc("POST /api/templates/{id}/preview", handler.requireUser(handler.previewTemplate))
	mux.HandleFunc("POST /api/admin/templates", handler.requireAdmin(handler.uploadTemplate))
	mux.HandleFunc("DELETE /api/admin/templates/{id}", handler.requireAdmin(handler.deleteTemplate))
	mux.HandleFunc("POST /api/resumes", handler.requireUser(handler.limitUser("resumes", rateSettings.PDFPerMinute, time.Minute, handler.createResume)))
	mux.HandleFunc("POST /api/pdf", handler.requireUser(handler.limitUser("pdf", rateSettings.PDFPerMinute, time.Minute, handler.downloadPDF)))
	if mcpHandler != nil {
		mux.Handle("/mcp", mcpHandler)
	}
	mux.Handle("/", handler.frontend())
	return recoverMiddleware(logger, securityHeaders(handler.limitWeb(mux)))
}

func (h *Handler) publicConfig(response http.ResponseWriter, _ *http.Request) {
	writeJSON(response, http.StatusOK, map[string]any{"recaptcha": map[string]any{"enabled": h.captcha.Enabled(), "siteKey": h.captcha.SiteKey()}})
}

func (h *Handler) health(response http.ResponseWriter, _ *http.Request) {
	s3Status := "not_configured"
	if h.generator.StorageConfigured() {
		s3Status = "configured"
	}
	writeJSON(response, http.StatusOK, map[string]any{
		"status": "ok", "s3": s3Status, "pdf": h.generator.PDFStats(),
	})
}

func (h *Handler) createResume(response http.ResponseWriter, request *http.Request) {
	if !h.generator.StorageConfigured() {
		writeJSON(response, http.StatusServiceUnavailable, map[string]string{"error": "S3-хранилище не настроено"})
		return
	}
	resume, ok := decodeResume(response, request)
	if !ok {
		return
	}
	stored, err := h.generator.GenerateWithTemplate(request.Context(), resume, request.URL.Query().Get("templateId"))
	if err != nil {
		h.handleError(response, request, err)
		return
	}
	writeJSON(response, http.StatusCreated, stored)
}

func (h *Handler) downloadPDF(response http.ResponseWriter, request *http.Request) {
	resume, ok := decodeResume(response, request)
	if !ok {
		return
	}
	output, err := h.generator.PDFWithTemplate(request.Context(), resume, request.URL.Query().Get("templateId"))
	if err != nil {
		h.handleError(response, request, err)
		return
	}
	filename := url.PathEscape(safeFilename(resume.Name) + ".pdf")
	response.Header().Set("Content-Type", "application/pdf")
	response.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="resume.pdf"; filename*=UTF-8''%s`, filename))
	response.Header().Set("Cache-Control", "no-store")
	response.WriteHeader(http.StatusOK)
	_, _ = response.Write(output)
}

func (h *Handler) handleError(response http.ResponseWriter, request *http.Request, err error) {
	status := http.StatusInternalServerError
	message := "Не удалось сформировать PDF. Попробуйте ещё раз"
	if errors.Is(err, templates.ErrNotFound) {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "Выбранный шаблон не найден"})
		return
	}
	if errors.Is(err, request.Context().Err()) {
		status = http.StatusGatewayTimeout
		message = "Превышено время ожидания генерации PDF"
	}
	h.logger.Error("request failed", "method", request.Method, "path", request.URL.Path, "error", err)
	writeJSON(response, status, map[string]string{"error": message})
}

func (h *Handler) frontend() http.Handler {
	indexPath := filepath.Join(h.distDir, "index.html")
	if _, err := os.Stat(indexPath); err != nil {
		return http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			http.Error(response, "frontend is not built", http.StatusNotFound)
		})
	}
	files := http.FileServer(http.Dir(h.distDir))
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if strings.HasPrefix(request.URL.Path, "/api/") {
			http.NotFound(response, request)
			return
		}
		cleanPath := strings.TrimPrefix(filepath.Clean("/"+request.URL.Path), "/")
		requested := filepath.Join(h.distDir, cleanPath)
		if info, err := os.Stat(requested); err == nil && !info.IsDir() {
			files.ServeHTTP(response, request)
			return
		}
		http.ServeFile(response, request, indexPath)
	})
}

func decodeResume(response http.ResponseWriter, request *http.Request) (model.Resume, bool) {
	request.Body = http.MaxBytesReader(response, request.Body, maxRequestBody)
	decoder := json.NewDecoder(request.Body)
	var resume model.Resume
	if err := decoder.Decode(&resume); err != nil {
		var sizeError *http.MaxBytesError
		if errors.As(err, &sizeError) {
			writeJSON(response, http.StatusRequestEntityTooLarge, map[string]string{"error": "Размер запроса превышает 8 МБ"})
			return model.Resume{}, false
		}
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "Некорректные данные резюме"})
		return model.Resume{}, false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "Некорректные данные резюме"})
		return model.Resume{}, false
	}
	if strings.TrimSpace(resume.Name) == "" {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "Укажите имя кандидата"})
		return model.Resume{}, false
	}
	return resume, true
}

func writeJSON(response http.ResponseWriter, status int, value any) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(value)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("X-Content-Type-Options", "nosniff")
		response.Header().Set("X-Frame-Options", "SAMEORIGIN")
		response.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(response, request)
	})
}

func recoverMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("panic recovered", "path", request.URL.Path, "panic", recovered)
				writeJSON(response, http.StatusInternalServerError, map[string]string{"error": "Внутренняя ошибка сервера"})
			}
		}()
		next.ServeHTTP(response, request)
	})
}

var unsafeFilenameRE = regexp.MustCompile(`[^a-zA-Zа-яА-ЯёЁ0-9-_ ]+`)

func safeFilename(value string) string {
	value = strings.Join(strings.Fields(unsafeFilenameRE.ReplaceAllString(value, "")), "-")
	if value == "" {
		return "resume"
	}
	return value
}
