package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"wallet-service/internal/domain"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type UserService interface {
	Create(ctx context.Context, name, email string) (*domain.User, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
	GetAll(ctx context.Context, limit, offset int) ([]domain.User, error)
	Update(ctx context.Context, id uuid.UUID, name, email string) (*domain.User, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type UserHandler struct {
	service UserService
	log     *slog.Logger
}

func NewUserHandler(service UserService, log *slog.Logger) *UserHandler {
	return &UserHandler{service: service, log: log}
}

func (h *UserHandler) RegisterPublicRoutes(r chi.Router) {
	r.Get("/users", h.GetAll)
	r.Get("/users/{id}", h.GetByID)
}

func (h *UserHandler) RegisterProtectedRoutes(r chi.Router) {
	r.Put("/users/{id}", h.Update)
	r.Delete("/users/{id}", h.Delete)
}

type updateUserRequest struct {
	Name  string `json:"name" example:"Ivan Sidorov"`
	Email string `json:"email" example:"ivan.new@example.com"`
}

// GetByID godoc
// @Summary      Получить пользователя по ID
// @Tags         users
// @Produce      json
// @Param        id   path      string  true  "User UUID"
// @Success      200  {object}  domain.User
// @Failure      400,404  {object}  ErrorResponse
// @Router       /users/{id} [get]
func (h *UserHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, h.log, http.StatusBadRequest, "invalid user id format", err)
		return
	}

	user, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			writeError(w, r, h.log, http.StatusNotFound, err.Error(), err)
			return
		}
		writeError(w, r, h.log, http.StatusInternalServerError, "failed to get user", err)
		return
	}

	writeJSON(w, http.StatusOK, user)
}

// GetAll godoc
// @Summary      Список пользователей
// @Tags         users
// @Produce      json
// @Param        limit   query     int  false  "Лимит записей"
// @Param        offset  query     int  false  "Смещение"
// @Success      200     {array}   domain.User
// @Router       /users [get]
func (h *UserHandler) GetAll(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	users, err := h.service.GetAll(r.Context(), limit, offset)
	if err != nil {
		writeError(w, r, h.log, http.StatusInternalServerError, "failed to get users", err)
		return
	}

	writeJSON(w, http.StatusOK, users)
}

// Update godoc
// @Summary      Обновить пользователя
// @Tags         users
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id     path      string             true  "User UUID"
// @Param        input  body      updateUserRequest  true  "Новые данные пользователя"
// @Success      200    {object}  domain.User
// @Failure      400    {object}  ErrorResponse
// @Failure      401    {object}  ErrorResponse
// @Failure      403    {object}  ErrorResponse
// @Failure      404    {object}  ErrorResponse
// @Failure      409    {object}  ErrorResponse
// @Router       /users/{id} [put]
func (h *UserHandler) Update(w http.ResponseWriter, r *http.Request) {
	currentUserID, ok := GetUserIDFromContext(r.Context())
	if !ok {
		writeError(w, r, h.log, http.StatusUnauthorized, "unauthorized", domain.ErrUnauthorized)
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, h.log, http.StatusBadRequest, "invalid user id format", err)
		return
	}

	if id != currentUserID {
		writeError(w, r, h.log, http.StatusForbidden, "you can only update your own profile", domain.ErrForbidden)
		return
	}

	var req updateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, h.log, http.StatusBadRequest, "invalid request body", err)
		return
	}

	user, err := h.service.Update(r.Context(), id, req.Name, req.Email)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidUserInput):
			writeError(w, r, h.log, http.StatusBadRequest, err.Error(), err)
		case errors.Is(err, domain.ErrUserNotFound):
			writeError(w, r, h.log, http.StatusNotFound, err.Error(), err)
		case errors.Is(err, domain.ErrUserAlreadyExists):
			writeError(w, r, h.log, http.StatusConflict, err.Error(), err)
		default:
			writeError(w, r, h.log, http.StatusInternalServerError, "failed to update user", err)
		}
		return
	}

	writeJSON(w, http.StatusOK, user)
}

// Delete godoc
// @Summary      Удалить пользователя
// @Tags         users
// @Security     BearerAuth
// @Param        id   path  string  true  "User UUID"
// @Success      204  "No Content"
// @Failure      400,401,403,404,409  {object}  ErrorResponse
// @Router       /users/{id} [delete]
func (h *UserHandler) Delete(w http.ResponseWriter, r *http.Request) {
	currentUserID, ok := GetUserIDFromContext(r.Context())
	if !ok {
		writeError(w, r, h.log, http.StatusUnauthorized, "unauthorized", domain.ErrUnauthorized)
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, h.log, http.StatusBadRequest, "invalid user id format", err)
		return
	}

	if id != currentUserID {
		writeError(w, r, h.log, http.StatusForbidden, "you can only delete your own profile", domain.ErrForbidden)
		return
	}

	if err := h.service.Delete(r.Context(), id); err != nil {
		switch {
		case errors.Is(err, domain.ErrUserNotFound):
			writeError(w, r, h.log, http.StatusNotFound, err.Error(), err)
		case errors.Is(err, domain.ErrUserHasWallets):
			writeError(w, r, h.log, http.StatusConflict, err.Error(), err)
		default:
			writeError(w, r, h.log, http.StatusInternalServerError, "failed to delete user", err)
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
