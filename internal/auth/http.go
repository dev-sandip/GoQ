package auth

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"strings"

	"github.com/dev-sandip/GoQ/internal/platform/httpx"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"
)

// Handler translates HTTP requests into auth service calls.
type Handler struct {
	service *Service
	logger  *slog.Logger
}

func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

func (h *Handler) Register(mux *http.ServeMux, observe func(string, http.Handler) http.Handler) {
	mux.Handle("POST /v1/auth/register", observe("/v1/auth/register", http.HandlerFunc(h.register)))
	mux.Handle("POST /v1/auth/login", observe("/v1/auth/login", http.HandlerFunc(h.login)))
	mux.Handle("POST /v1/auth/logout", observe("/v1/auth/logout", h.authenticated(h.logout)))
	mux.Handle("GET /v1/auth/me", observe("/v1/auth/me", h.authenticated(h.me)))
	mux.Handle("GET /v1/admin/users/{id}", observe("/v1/admin/users/{id}", h.authenticated(h.adminUser)))
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var input NewUser
	if !decodeAuthJSON(w, r, &input) {
		return
	}
	user, err := h.service.Register(r.Context(), input)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, user)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var input Credentials
	if !decodeAuthJSON(w, r, &input) {
		return
	}
	session, err := h.service.Login(r.Context(), input)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, session)
}

func (h *Handler) authenticated(next func(http.ResponseWriter, *http.Request, User, string)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		values := r.Header.Values("Authorization")
		if len(values) != 1 {
			h.writeError(w, r, ErrUnauthenticated)
			return
		}
		parts := strings.Fields(values[0])
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			h.writeError(w, r, ErrUnauthenticated)
			return
		}
		user, err := h.service.Authenticate(r.Context(), parts[1])
		if err != nil {
			h.writeError(w, r, err)
			return
		}
		next(w, r, user, parts[1])
	})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request, _ User, token string) {
	if err := h.service.Logout(r.Context(), token); err != nil {
		h.writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, _ *http.Request, user User, _ string) {
	httpx.WriteJSON(w, http.StatusOK, user)
}

func (h *Handler) adminUser(w http.ResponseWriter, r *http.Request, actor User, _ string) {
	if actor.Role != RoleAdmin {
		h.writeError(w, r, ErrForbidden)
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		h.writeError(w, r, ErrInvalidID)
		return
	}
	user, err := h.service.AdminUser(r.Context(), actor, id)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, user)
}

func decodeAuthJSON(w http.ResponseWriter, r *http.Request, value any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		httpx.WriteProblem(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send application/json.")
		return false
	}
	body := http.MaxBytesReader(w, r.Body, 8*1024)
	err = json.UnmarshalRead(body, value, json.RejectUnknownMembers(true))
	if err == nil {
		return true
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		httpx.WriteProblem(w, http.StatusRequestEntityTooLarge, "request_too_large", "Request exceeds 8 KiB.")
		return false
	}
	httpx.WriteProblem(w, http.StatusBadRequest, "invalid_json", "Send a single JSON object with supported fields.")
	return false
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalidUser):
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid_user", ErrInvalidUser.Error())
	case errors.Is(err, ErrEmailTaken):
		httpx.WriteProblem(w, http.StatusConflict, "email_taken", ErrEmailTaken.Error())
	case errors.Is(err, ErrInvalidCredentials):
		httpx.WriteProblem(w, http.StatusUnauthorized, "invalid_credentials", ErrInvalidCredentials.Error())
	case errors.Is(err, ErrUnauthenticated):
		w.Header().Set("WWW-Authenticate", "Bearer")
		httpx.WriteProblem(w, http.StatusUnauthorized, "unauthenticated", ErrUnauthenticated.Error())
	case errors.Is(err, ErrForbidden):
		httpx.WriteProblem(w, http.StatusForbidden, "forbidden", ErrForbidden.Error())
	case errors.Is(err, ErrUserNotFound):
		httpx.WriteProblem(w, http.StatusNotFound, "user_not_found", ErrUserNotFound.Error())
	case errors.Is(err, ErrInvalidID):
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid_id", ErrInvalidID.Error())
	default:
		ctx := r.Context()
		h.logger.ErrorContext(ctx, "auth request failed", "route", r.Pattern,
			"request_id", httpx.RequestID(ctx).String(), "trace_id", trace.SpanContextFromContext(ctx).TraceID().String())
		httpx.WriteProblem(w, http.StatusInternalServerError, "internal_error", "Unable to process the request.")
	}
}
