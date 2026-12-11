package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"wallet-service/internal/domain"

	"github.com/go-chi/chi/v5"
)

type AuthService interface {
	Register(ctx context.Context, name, email, password string) (*domain.User, error)
	Login(ctx context.Context, email, password string) (string, error)
}

type AuthHandler struct {
	service AuthService
	log     *slog.Logger
}

func NewAuthHandler(service AuthService, log *slog.Logger) *AuthHandler {
	return &AuthHandler{
		service: service,
		log:     log,
	}
}

func (h *AuthHandler) RegisterRoutes(r chi.Router) {
	r.Route("/auth", func(r chi.Router) {
		r.Post("/register", h.Register)
		r.Post("/login", h.Login)
	})
}

type registerRequest struct {
	Name     string `json:"name" example:"Ivan Petrov"`
	Email    string `json:"email" example:"ivan@example.com"`
	Password string `json:"password" example:"secret123"`
}

type loginRequest struct {
	Email    string `json:"email" example:"ivan@example.com"`
	Password string `json:"password" example:"secret123"`
}

type loginResponse struct {
	AccessToken string `json:"access_token"`
}

// Register godoc
// @Summary      Регистрация нового пользователя
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        input  body      registerRequest  true  "Данные регистрации"
// @Success      201    {object}  domain.User
// @Failure      400    {object}  ErrorResponse
// @Failure      409    {object}  ErrorResponse
// @Router       /auth/register [post]
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, h.log, http.StatusBadRequest, "invalid request body", err)
		return
	}

	user, err := h.service.Register(r.Context(), req.Name, req.Email, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidUserInput):
			writeError(w, r, h.log, http.StatusBadRequest, err.Error(), err)
		case errors.Is(err, domain.ErrUserAlreadyExists):
			writeError(w, r, h.log, http.StatusConflict, err.Error(), err)
		default:
			writeError(w, r, h.log, http.StatusInternalServerError, "failed to register user", err)
		}
		return
	}

	writeJSON(w, http.StatusCreated, user)
}

// Login godoc
// @Summary      Вход в систему и получение JWT
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        input  body      loginRequest  true  "Учетные данные"
// @Success      200    {object}  loginResponse
// @Failure      400    {object}  ErrorResponse
// @Failure      401    {object}  ErrorResponse
// @Router       /auth/login [post]
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, h.log, http.StatusBadRequest, "invalid request body", err)
		return
	}

	jwtStr, err := h.service.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidCredentials) {
			writeError(w, r, h.log, http.StatusUnauthorized, err.Error(), err)
			return
		}
		writeError(w, r, h.log, http.StatusInternalServerError, "failed to login", err)
		return
	}

	writeJSON(w, http.StatusOK, loginResponse{AccessToken: jwtStr})
}
