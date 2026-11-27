package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/1BlackSmith/cv-generator/internal/auth"
	"github.com/1BlackSmith/cv-generator/internal/templates"
)

const maxTemplateUpload = 2 << 20

func (h *Handler) listTemplates(response http.ResponseWriter, request *http.Request) {
	items, err := h.templates.List(request.Context())
	if err != nil {
		h.handleError(response, request, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"templates": items})
}

func (h *Handler) previewTemplate(response http.ResponseWriter, request *http.Request) {
	resume, ok := decodeResume(response, request)
	if !ok {
		return
	}
	html, err := h.templates.Preview(request.Context(), request.PathValue("id"), resume)
	if err != nil {
		if errors.Is(err, templates.ErrNotFound) {
			writeJSON(response, http.StatusNotFound, map[string]string{"error": "Шаблон не найден"})
			return
		}
		h.handleError(response, request, err)
		return
	}
	response.Header().Set("Content-Type", "text/html; charset=utf-8")
	response.Header().Set("Content-Security-Policy", "default-src 'none'; img-src data:; style-src 'unsafe-inline'; script-src 'none'; frame-src 'none'")
	response.Header().Set("Cache-Control", "private, no-store")
	response.WriteHeader(http.StatusOK)
	_, _ = response.Write(html)
}

func (h *Handler) uploadTemplate(response http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(response, request.Body, maxTemplateUpload+(64<<10))
	if err := request.ParseMultipartForm(maxTemplateUpload); err != nil {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "Некорректная форма или слишком большой файл"})
		return
	}
	file, _, err := request.FormFile("file")
	if err != nil {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "Добавьте HTML-файл"})
		return
	}
	defer file.Close()
	source, err := io.ReadAll(io.LimitReader(file, maxTemplateUpload+1))
	if err != nil || len(source) > maxTemplateUpload {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "Шаблон должен быть меньше 2 МБ"})
		return
	}
	user := request.Context().Value(userContextKey{}).(auth.User)
	item, err := h.templates.Upload(request.Context(), request.FormValue("name"), strings.ToLower(request.FormValue("locale")), user.ID, source)
	if err != nil {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(response, http.StatusCreated, item)
}

func (h *Handler) deleteTemplate(response http.ResponseWriter, request *http.Request) {
	err := h.templates.Deactivate(request.Context(), request.PathValue("id"))
	if err != nil {
		if errors.Is(err, templates.ErrNotFound) {
			writeJSON(response, http.StatusNotFound, map[string]string{"error": "Шаблон не найден"})
			return
		}
		h.handleError(response, request, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}
