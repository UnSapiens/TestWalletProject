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
	return &UserHandler{
		service: service,
		log:     log,
	}
}

func (h *UserHandler) RegisterRoutes(r chi.Router) {
	r.Route("/users", func(r chi.Router) {
		r.Post("/", h.Create)
		r.Get("/", h.GetAll)
		r.Get("/{id}", h.GetByID)
		r.Put("/{id}", h.Update)
		r.Delete("/{id}", h.Delete)
	})
}

type createUserRequest struct {
	Name  string `json:"name" example:"Ivan Petrov"`
	Email string `json:"email" example:"ivan@example.com"`
}

type updateUserRequest struct {
	Name  string `json:"name" example:"Ivan Sidorov"`
	Email string `json:"email" example:"ivan.new@example.com"`
}

// Create godoc
// @Summary      Создать пользователя
// @Description  Создает нового пользователя в системе
// @Tags         users
// @Accept       json
// @Produce      json
// @Param        input  body      createUserRequest  true  "Данные пользователя"
// @Success      201    {object}  domain.User
// @Failure      400    {object}  ErrorResponse
// @Failure      409    {object}  ErrorResponse
// @Failure      500    {object}  ErrorResponse
// @Router       /users [post]
func (h *UserHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, h.log, http.StatusBadRequest, "invalid request body", err)
		return
	}

	user, err := h.service.Create(r.Context(), req.Name, req.Email)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidUserInput):
			writeError(w, r, h.log, http.StatusBadRequest, err.Error(), err)
		case errors.Is(err, domain.ErrUserAlreadyExists):
			writeError(w, r, h.log, http.StatusConflict, err.Error(), err)
		default:
			writeError(w, r, h.log, http.StatusInternalServerError, "failed to create user", err)
		}
		return
	}

	writeJSON(w, http.StatusCreated, user)
}

// GetByID godoc
// @Summary      Получить пользователя по ID
// @Description  Возвращает данные пользователя по его UUID
// @Tags         users
// @Produce      json
// @Param        id   path      string  true  "User UUID"
// @Success      200  {object}  domain.User
// @Failure      400  {object}  ErrorResponse
// @Failure      404  {object}  ErrorResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /users/{id} [get]
func (h *UserHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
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
// @Description  Возвращает список пользователей с пагинацией
// @Tags         users
// @Produce      json
// @Param        limit   query     int  false  "Лимит записей (по умолчанию 20)"
// @Param        offset  query     int  false  "Смещение (по умолчанию 0)"
// @Success      200     {array}   domain.User
// @Failure      500     {object}  ErrorResponse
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
// @Description  Обновляет имя и email пользователя по его UUID
// @Tags         users
// @Accept       json
// @Produce      json
// @Param        id     path      string             true  "User UUID"
// @Param        input  body      updateUserRequest  true  "Новые данные пользователя"
// @Success      200    {object}  domain.User
// @Failure      400    {object}  ErrorResponse
// @Failure      404    {object}  ErrorResponse
// @Failure      409    {object}  ErrorResponse
// @Failure      500    {object}  ErrorResponse
// @Router       /users/{id} [put]
func (h *UserHandler) Update(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		writeError(w, r, h.log, http.StatusBadRequest, "invalid user id format", err)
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
// @Description  Удаляет пользователя по UUID (запрещено, если у пользователя есть кошельки)
// @Tags         users
// @Param        id   path  string  true  "User UUID"
// @Success      204  "No Content"
// @Failure      400  {object}  ErrorResponse
// @Failure      404  {object}  ErrorResponse
// @Failure      409  {object}  ErrorResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /users/{id} [delete]
func (h *UserHandler) Delete(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		writeError(w, r, h.log, http.StatusBadRequest, "invalid user id format", err)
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
