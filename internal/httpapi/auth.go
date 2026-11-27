package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/1BlackSmith/cv-generator/internal/auth"
	"github.com/1BlackSmith/cv-generator/internal/captcha"
	"github.com/1BlackSmith/cv-generator/internal/ratelimit"
)

const sessionCookie = "folio_session"

type userContextKey struct{}

type credentials struct {
	Nickname       string `json:"nickname"`
	Password       string `json:"password"`
	RecaptchaToken string `json:"recaptchaToken"`
}

func (h *Handler) register(response http.ResponseWriter, request *http.Request) {
	input, ok := decodeCredentials(response, request)
	if !ok {
		return
	}
	if !h.verifyCaptcha(response, request, input.RecaptchaToken, "register") {
		return
	}
	user, session, err := h.auth.Register(request.Context(), input.Nickname, input.Password)
	switch {
	case err == nil:
		h.writeUserSession(response, http.StatusCreated, user, session)
	case errors.Is(err, auth.ErrNicknameExists):
		writeJSON(response, http.StatusConflict, map[string]string{"error": "Этот ник уже занят"})
	case errors.Is(err, auth.ErrInvalidNickname):
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "Ник должен начинаться с буквы или цифры и содержать до 40 символов. Допустимы латиница, кириллица, цифры, точка, дефис и подчёркивание."})
	case errors.Is(err, auth.ErrInvalidPassword):
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "Пароль должен содержать не менее 8 и не более 72 байт"})
	default:
		h.logger.Error("register user", "error", err)
		writeJSON(response, http.StatusInternalServerError, map[string]string{"error": "Не удалось создать аккаунт"})
	}
}

func (h *Handler) login(response http.ResponseWriter, request *http.Request) {
	input, ok := decodeCredentials(response, request)
	if !ok {
		return
	}
	if !h.verifyCaptcha(response, request, input.RecaptchaToken, "login") {
		return
	}
	user, err := h.auth.Authenticate(request.Context(), input.Nickname, input.Password)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			writeJSON(response, http.StatusUnauthorized, map[string]string{"error": "Неверный ник или пароль"})
		} else {
			h.logger.Error("authenticate user", "error", err)
			writeJSON(response, http.StatusInternalServerError, map[string]string{"error": "Не удалось войти"})
		}
		return
	}
	session, err := h.auth.CreateSession(request.Context(), user.ID)
	if err != nil {
		h.logger.Error("create session", "error", err)
		writeJSON(response, http.StatusInternalServerError, map[string]string{"error": "Не удалось войти"})
		return
	}
	h.writeUserSession(response, http.StatusOK, user, session)
}

func (h *Handler) verifyCaptcha(response http.ResponseWriter, request *http.Request, token, action string) bool {
	err := h.captcha.Verify(request.Context(), token, action, ratelimit.ClientIP(request))
	if err == nil {
		return true
	}
	if errors.Is(err, captcha.ErrRejected) {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "Проверка reCAPTCHA не пройдена"})
		return false
	}
	h.logger.Error("reCAPTCHA unavailable", "error", err)
	writeJSON(response, http.StatusServiceUnavailable, map[string]string{"error": "Сервис проверки временно недоступен"})
	return false
}

func (h *Handler) writeUserSession(response http.ResponseWriter, status int, user auth.User, session auth.Session) {
	http.SetCookie(response, &http.Cookie{
		Name: sessionCookie, Value: session.Token, Path: "/", HttpOnly: true, Secure: h.cookieSecure,
		SameSite: http.SameSiteLaxMode, Expires: session.ExpiresAt, MaxAge: int(time.Until(session.ExpiresAt).Seconds()),
	})
	writeJSON(response, status, map[string]any{"user": user})
}

func (h *Handler) logout(response http.ResponseWriter, request *http.Request) {
	cookie, _ := request.Cookie(sessionCookie)
	if cookie != nil {
		_ = h.auth.DeleteSession(request.Context(), cookie.Value)
	}
	http.SetCookie(response, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, Secure: h.cookieSecure,
		SameSite: http.SameSiteLaxMode, MaxAge: -1, Expires: time.Unix(0, 0),
	})
	response.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(response http.ResponseWriter, request *http.Request) {
	user, ok := h.requestUser(request)
	if !ok {
		writeJSON(response, http.StatusUnauthorized, map[string]string{"error": "Требуется авторизация"})
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"user": user})
}

func (h *Handler) requireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		user, ok := h.requestUser(request)
		if !ok {
			writeJSON(response, http.StatusUnauthorized, map[string]string{"error": "Требуется авторизация"})
			return
		}
		next(response, request.WithContext(context.WithValue(request.Context(), userContextKey{}, user)))
	}
}

func (h *Handler) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return h.requireUser(func(response http.ResponseWriter, request *http.Request) {
		user := request.Context().Value(userContextKey{}).(auth.User)
		if user.Role != "admin" {
			writeJSON(response, http.StatusForbidden, map[string]string{"error": "Требуются права администратора"})
			return
		}
		next(response, request)
	})
}

func (h *Handler) requestUser(request *http.Request) (auth.User, bool) {
	if user, ok := request.Context().Value(userContextKey{}).(auth.User); ok {
		return user, true
	}
	cookie, err := request.Cookie(sessionCookie)
	if err != nil {
		return auth.User{}, false
	}
	user, err := h.auth.UserBySession(request.Context(), cookie.Value)
	return user, err == nil
}

func decodeCredentials(response http.ResponseWriter, request *http.Request) (credentials, bool) {
	request.Body = http.MaxBytesReader(response, request.Body, 8<<10)
	var input credentials
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "Некорректные данные"})
		return credentials{}, false
	}
	return input, true
}
