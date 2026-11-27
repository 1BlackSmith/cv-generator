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
	Email          string `json:"email"`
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
	user, err := h.auth.Register(request.Context(), input.Email, input.Password)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, auth.ErrEmailExists) {
			status = http.StatusConflict
		}
		writeJSON(response, status, map[string]string{"error": err.Error()})
		return
	}
	token, err := h.auth.CreateVerificationToken(request.Context(), user.ID)
	if err != nil {
		h.handleError(response, request, err)
		return
	}
	if err := h.email.SendVerification(request.Context(), user.Email, token); err != nil {
		h.logger.Error("send verification email", "error", err)
		writeJSON(response, http.StatusServiceUnavailable, map[string]string{"error": "Не удалось отправить письмо. Попробуйте повторить отправку позже"})
		return
	}
	writeJSON(response, http.StatusAccepted, map[string]string{"message": "Письмо с подтверждением отправлено", "email": user.Email})
}

func (h *Handler) login(response http.ResponseWriter, request *http.Request) {
	input, ok := decodeCredentials(response, request)
	if !ok {
		return
	}
	if !h.verifyCaptcha(response, request, input.RecaptchaToken, "login") {
		return
	}
	user, err := h.auth.Authenticate(request.Context(), input.Email, input.Password)
	if err != nil {
		if errors.Is(err, auth.ErrEmailNotVerified) {
			writeJSON(response, http.StatusForbidden, map[string]string{"error": "Сначала подтвердите email"})
			return
		}
		writeJSON(response, http.StatusUnauthorized, map[string]string{"error": "Неверный email или пароль"})
		return
	}
	h.createUserSession(response, request, user)
}

func (h *Handler) resendVerification(response http.ResponseWriter, request *http.Request) {
	input, ok := decodeCredentials(response, request)
	if !ok {
		return
	}
	if !h.verifyCaptcha(response, request, input.RecaptchaToken, "resend") {
		return
	}
	user, found, err := h.auth.UnverifiedUser(request.Context(), input.Email)
	if err != nil {
		h.handleError(response, request, err)
		return
	}
	if found {
		token, tokenErr := h.auth.CreateVerificationToken(request.Context(), user.ID)
		if tokenErr != nil {
			h.handleError(response, request, tokenErr)
			return
		}
		if sendErr := h.email.SendVerification(request.Context(), user.Email, token); sendErr != nil {
			h.logger.Error("resend verification email", "error", sendErr)
			writeJSON(response, http.StatusServiceUnavailable, map[string]string{"error": "Не удалось отправить письмо"})
			return
		}
	}
	writeJSON(response, http.StatusAccepted, map[string]string{"message": "Если аккаунт ожидает подтверждения, письмо отправлено"})
}

func (h *Handler) confirmEmail(response http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(response, request.Body, 4<<10)
	var input struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil || input.Token == "" {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "Некорректная ссылка подтверждения"})
		return
	}
	if err := h.auth.VerifyEmail(request.Context(), input.Token); err != nil {
		if errors.Is(err, auth.ErrInvalidToken) {
			writeJSON(response, http.StatusBadRequest, map[string]string{"error": "Ссылка недействительна или уже использована"})
			return
		}
		h.handleError(response, request, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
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

func (h *Handler) createUserSession(response http.ResponseWriter, request *http.Request, user auth.User) {
	token, expiresAt, err := h.auth.CreateSession(request.Context(), user.ID)
	if err != nil {
		h.handleError(response, request, err)
		return
	}
	http.SetCookie(response, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true, Secure: h.cookieSecure,
		SameSite: http.SameSiteLaxMode, Expires: expiresAt, MaxAge: int(time.Until(expiresAt).Seconds()),
	})
	writeJSON(response, http.StatusOK, map[string]any{"user": user})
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
