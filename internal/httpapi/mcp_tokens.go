package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/1BlackSmith/cv-generator/internal/auth"
)

func (h *Handler) listMCPTokens(response http.ResponseWriter, request *http.Request) {
	user := request.Context().Value(userContextKey{}).(auth.User)
	tokens, err := h.auth.ListMCPTokens(request.Context(), user.ID)
	if err != nil {
		h.handleError(response, request, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"tokens": tokens})
}

func (h *Handler) createMCPToken(response http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(response, request.Body, 4<<10)
	var input struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "Некорректные данные"})
		return
	}
	user := request.Context().Value(userContextKey{}).(auth.User)
	metadata, token, err := h.auth.CreateMCPToken(request.Context(), user.ID, input.Name)
	if err != nil {
		if errors.Is(err, auth.ErrTooManyMCPTokens) {
			writeJSON(response, http.StatusConflict, map[string]string{"error": "Можно иметь не более пяти активных MCP-токенов"})
			return
		}
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	response.Header().Set("Cache-Control", "no-store")
	writeJSON(response, http.StatusCreated, map[string]any{"metadata": metadata, "token": token})
}

func (h *Handler) revokeMCPToken(response http.ResponseWriter, request *http.Request) {
	user := request.Context().Value(userContextKey{}).(auth.User)
	err := h.auth.RevokeMCPToken(request.Context(), user.ID, request.PathValue("id"))
	if errors.Is(err, auth.ErrInvalidToken) {
		writeJSON(response, http.StatusNotFound, map[string]string{"error": "Токен не найден"})
		return
	}
	if err != nil {
		h.handleError(response, request, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}
