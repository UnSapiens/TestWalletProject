package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"wallet-service/internal/domain"

	"github.com/go-chi/chi/v5"
)

type WalletService interface {
	Create(ctx context.Context, userID uuid.UUID, initialBalance int64) (*domain.Wallet, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Wallet, error)
	GetAll(ctx context.Context, limit, offset int) ([]domain.Wallet, error)
	Delete(ctx context.Context, id uuid.UUID) error
	ProcessOperation(ctx context.Context, op domain.WalletOperation) (*domain.Wallet, error)
}

type WalletHandler struct {
	service WalletService
	log     *slog.Logger
}

func NewWalletHandler(service WalletService, log *slog.Logger) *WalletHandler {
	return &WalletHandler{
		service: service,
		log:     log,
	}
}

func (h *WalletHandler) RegisterRoutes(r chi.Router) {
	// Главный эндпоинт по условию ТЗ: POST /api/v1/wallet
	r.Post("/wallet", h.ProcessOperation)

	// Эндпоинты управления кошельками: /api/v1/wallets
	r.Route("/wallets", func(r chi.Router) {
		r.Post("/", h.Create)
		r.Get("/", h.GetAll)
		r.Get("/{walletId}", h.GetByID)
		r.Delete("/{walletId}", h.Delete)
	})
}

type createWalletRequest struct {
	UserID         uuid.UUID `json:"user_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	InitialBalance int64     `json:"initial_balance" example:"1000"`
}

// ProcessOperation godoc
// @Summary      Пополнение или списание средств
// @Description  Выполняет операцию DEPOSIT или WITHDRAW по указанному кошельку
// @Tags         wallets
// @Accept       json
// @Produce      json
// @Param        input  body      domain.WalletOperation  true  "Параметры операции"
// @Success      200    {object}  domain.Wallet
// @Failure      400    {object}  ErrorResponse
// @Failure      404    {object}  ErrorResponse
// @Failure      500    {object}  ErrorResponse
// @Router       /wallet [post]
func (h *WalletHandler) ProcessOperation(w http.ResponseWriter, r *http.Request) {
	var op domain.WalletOperation
	if err := json.NewDecoder(r.Body).Decode(&op); err != nil {
		writeError(w, r, h.log, http.StatusBadRequest, "invalid request body", err)
		return
	}

	if op.WalletID == uuid.Nil {
		writeError(w, r, h.log, http.StatusBadRequest, "walletId is required", nil)
		return
	}

	wallet, err := h.service.ProcessOperation(r.Context(), op)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrWalletNotFound):
			writeError(w, r, h.log, http.StatusNotFound, err.Error(), err)
		case errors.Is(err, domain.ErrInsufficientFunds),
			errors.Is(err, domain.ErrInvalidOperation),
			errors.Is(err, domain.ErrInvalidAmount):
			writeError(w, r, h.log, http.StatusBadRequest, err.Error(), err)
		default:
			writeError(w, r, h.log, http.StatusInternalServerError, "failed to process wallet operation", err)
		}
		return
	}

	writeJSON(w, http.StatusOK, wallet)
}

// Create godoc
// @Summary      Создать кошелек
// @Description  Создает новый кошелек для существующего пользователя
// @Tags         wallets
// @Accept       json
// @Produce      json
// @Param        input  body      createWalletRequest  true  "Данные для создания кошелька"
// @Success      201    {object}  domain.Wallet
// @Failure      400    {object}  ErrorResponse
// @Failure      404    {object}  ErrorResponse
// @Failure      500    {object}  ErrorResponse
// @Router       /wallets [post]
func (h *WalletHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createWalletRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, h.log, http.StatusBadRequest, "invalid request body", err)
		return
	}

	if req.UserID == uuid.Nil {
		writeError(w, r, h.log, http.StatusBadRequest, "user_id is required", nil)
		return
	}

	wallet, err := h.service.Create(r.Context(), req.UserID, req.InitialBalance)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrUserNotFound):
			writeError(w, r, h.log, http.StatusNotFound, err.Error(), err)
		case errors.Is(err, domain.ErrInvalidAmount):
			writeError(w, r, h.log, http.StatusBadRequest, err.Error(), err)
		default:
			writeError(w, r, h.log, http.StatusInternalServerError, "failed to create wallet", err)
		}
		return
	}

	writeJSON(w, http.StatusCreated, wallet)
}

// GetByID godoc
// @Summary      Получить баланс кошелька
// @Description  Возвращает информацию о кошельке и его текущий баланс по UUID
// @Tags         wallets
// @Produce      json
// @Param        walletId  path      string  true  "Wallet UUID"
// @Success      200       {object}  domain.Wallet
// @Failure      400       {object}  ErrorResponse
// @Failure      404       {object}  ErrorResponse
// @Failure      500       {object}  ErrorResponse
// @Router       /wallets/{walletId} [get]
func (h *WalletHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "walletId")
	id, err := uuid.Parse(idStr)
	if err != nil {
		writeError(w, r, h.log, http.StatusBadRequest, "invalid walletId format", err)
		return
	}

	wallet, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrWalletNotFound) {
			writeError(w, r, h.log, http.StatusNotFound, err.Error(), err)
			return
		}
		writeError(w, r, h.log, http.StatusInternalServerError, "failed to get wallet", err)
		return
	}

	writeJSON(w, http.StatusOK, wallet)
}

// GetAll godoc
// @Summary      Список кошельков
// @Description  Возвращает список кошельков с пагинацией
// @Tags         wallets
// @Produce      json
// @Param        limit   query     int  false  "Лимит записей (по умолчанию 20)"
// @Param        offset  query     int  false  "Смещение (по умолчанию 0)"
// @Success      200     {array}   domain.Wallet
// @Failure      500     {object}  ErrorResponse
// @Router       /wallets [get]
func (h *WalletHandler) GetAll(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	wallets, err := h.service.GetAll(r.Context(), limit, offset)
	if err != nil {
		writeError(w, r, h.log, http.StatusInternalServerError, "failed to get wallets", err)
		return
	}

	writeJSON(w, http.StatusOK, wallets)
}

// Delete godoc
// @Summary      Удалить кошелек
// @Description  Удаляет кошелек по UUID
// @Tags         wallets
// @Param        walletId  path  string  true  "Wallet UUID"
// @Success      204       "No Content"
// @Failure      400       {object}  ErrorResponse
// @Failure      404       {object}  ErrorResponse
// @Failure      500       {object}  ErrorResponse
// @Router       /wallets/{walletId} [delete]
func (h *WalletHandler) Delete(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "walletId")
	id, err := uuid.Parse(idStr)
	if err != nil {
		writeError(w, r, h.log, http.StatusBadRequest, "invalid walletId format", err)
		return
	}

	if err := h.service.Delete(r.Context(), id); err != nil {
		if errors.Is(err, domain.ErrWalletNotFound) {
			writeError(w, r, h.log, http.StatusNotFound, err.Error(), err)
			return
		}
		writeError(w, r, h.log, http.StatusInternalServerError, "failed to delete wallet", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
