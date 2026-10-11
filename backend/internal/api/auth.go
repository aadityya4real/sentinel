package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	browserauth "github.com/aadityya4real/sentinel/backend/internal/auth"
)

// AuthHandler exposes the single-administrator browser session endpoints.
type AuthHandler struct{ sessions *browserauth.Manager }

func NewAuthHandler(sessions *browserauth.Manager) (*AuthHandler, error) {
	if sessions == nil {
		return nil, errors.New("browser session manager is required")
	}
	return &AuthHandler{sessions: sessions}, nil
}

func (h *AuthHandler) Login(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	if !acceptsJSON(request.Header.Get("Content-Type")) {
		writeError(writer, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be application/json")
		return
	}
	var input struct {
		Password string `json:"password"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_login_request", "login request is invalid")
		return
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(writer, http.StatusBadRequest, "invalid_login_request", "login request is invalid")
		return
	}
	if ok, wait := h.sessions.CheckLogin(request, input.Password); !ok {
		if wait > 0 {
			writer.Header().Set("Retry-After", strconv.Itoa(int((wait+time.Second-1)/time.Second)))
			writeError(writer, http.StatusTooManyRequests, "login_rate_limited", "login is temporarily unavailable; try again later")
			return
		}
		writeError(writer, http.StatusUnauthorized, "invalid_credentials", "administrator credentials are invalid")
		return
	}
	csrf, expiresAt, err := h.sessions.CreateSession(writer)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "session_unavailable", "could not create a browser session")
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"authenticated": true, "csrf_token": csrf, "expires_at": expiresAt.UTC()})
}

func (h *AuthHandler) Session(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	writeJSON(writer, http.StatusOK, map[string]bool{"authenticated": true})
}

func (h *AuthHandler) CSRF(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	token, ok := h.sessions.CSRFToken(request)
	if !ok {
		writeError(writer, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	writeJSON(writer, http.StatusOK, map[string]string{"csrf_token": token})
}

func (h *AuthHandler) Logout(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	h.sessions.RevokeSession(writer, request)
	writeJSON(writer, http.StatusOK, map[string]bool{"authenticated": false})
}
