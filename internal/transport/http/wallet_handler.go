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

type WalletService interface {
	Create(ctx context.Context, userID uuid.UUID, initialBalance int64) (*domain.Wallet, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Wallet, error)
	GetAll(ctx context.Context, limit, offset int) ([]domain.Wallet, error)
	Delete(ctx context.Context, currentUserID, walletID uuid.UUID) error
	ProcessOperation(ctx context.Context, currentUserID uuid.UUID, op domain.WalletOperation) (*domain.Wallet, error)
}

type WalletHandler struct {
	service WalletService
	log     *slog.Logger
}

func NewWalletHandler(service WalletService, log *slog.Logger) *WalletHandler {
	return &WalletHandler{service: service, log: log}
}

func (h *WalletHandler) RegisterPublicRoutes(r chi.Router) {
	r.Get("/wallets", h.GetAll)
	r.Get("/wallets/{walletId}", h.GetByID)
}

func (h *WalletHandler) RegisterProtectedRoutes(r chi.Router) {
	r.Post("/wallet", h.ProcessOperation)
	r.Post("/wallets", h.Create)
	r.Delete("/wallets/{walletId}", h.Delete)
}

type createWalletRequest struct {
	InitialBalance int64 `json:"initial_balance" example:"1000"`
}

// ProcessOperation godoc
// @Summary      Пополнение или списание средств
// @Tags         wallets
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        Idempotency-Key  header    string                  false  "Уникальный ключ операции (UUID)"
// @Param        input            body      domain.WalletOperation  true   "Параметры операции"
// @Success      200              {object}  domain.Wallet
// @Failure      400,401,403,404  {object}  ErrorResponse
// @Router       /wallet [post]
func (h *WalletHandler) ProcessOperation(w http.ResponseWriter, r *http.Request) {
	currentUserID, ok := GetUserIDFromContext(r.Context())
	if !ok {
		writeError(w, r, h.log, http.StatusUnauthorized, "unauthorized", domain.ErrUnauthorized)
		return
	}

	var op domain.WalletOperation
	if err := json.NewDecoder(r.Body).Decode(&op); err != nil {
		writeError(w, r, h.log, http.StatusBadRequest, "invalid request body", err)
		return
	}

	if op.WalletID == uuid.Nil {
		writeError(w, r, h.log, http.StatusBadRequest, "walletId is required", nil)
		return
	}

	op.IdempotencyKey = r.Header.Get("Idempotency-Key")

	wallet, err := h.service.ProcessOperation(r.Context(), currentUserID, op)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrWalletNotFound):
			writeError(w, r, h.log, http.StatusNotFound, err.Error(), err)
		case errors.Is(err, domain.ErrForbidden):
			writeError(w, r, h.log, http.StatusForbidden, err.Error(), err)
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
// @Tags         wallets
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        input            body      createWalletRequest  true  "Начальный баланс"
// @Success      201              {object}  domain.Wallet
// @Failure      400,401,404      {object}  ErrorResponse
// @Router       /wallets [post]
func (h *WalletHandler) Create(w http.ResponseWriter, r *http.Request) {
	currentUserID, ok := GetUserIDFromContext(r.Context())
	if !ok {
		writeError(w, r, h.log, http.StatusUnauthorized, "unauthorized", domain.ErrUnauthorized)
		return
	}

	var req createWalletRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, h.log, http.StatusBadRequest, "invalid request body", err)
		return
	}

	wallet, err := h.service.Create(r.Context(), currentUserID, req.InitialBalance)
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
// @Tags         wallets
// @Produce      json
// @Param        walletId  path      string  true  "Wallet UUID"
// @Success      200       {object}  domain.Wallet
// @Failure      400,404   {object}  ErrorResponse
// @Router       /wallets/{walletId} [get]
func (h *WalletHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "walletId"))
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
// @Tags         wallets
// @Produce      json
// @Param        limit   query     int  false  "Лимит записей"
// @Param        offset  query     int  false  "Смещение"
// @Success      200     {array}   domain.Wallet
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
// @Tags         wallets
// @Security     BearerAuth
// @Param        walletId  path  string  true  "Wallet UUID"
// @Success      204       "No Content"
// @Failure      400,401,403,404  {object}  ErrorResponse
// @Router       /wallets/{walletId} [delete]
func (h *WalletHandler) Delete(w http.ResponseWriter, r *http.Request) {
	currentUserID, ok := GetUserIDFromContext(r.Context())
	if !ok {
		writeError(w, r, h.log, http.StatusUnauthorized, "unauthorized", domain.ErrUnauthorized)
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "walletId"))
	if err != nil {
		writeError(w, r, h.log, http.StatusBadRequest, "invalid walletId format", err)
		return
	}

	if err := h.service.Delete(r.Context(), currentUserID, id); err != nil {
		switch {
		case errors.Is(err, domain.ErrWalletNotFound):
			writeError(w, r, h.log, http.StatusNotFound, err.Error(), err)
		case errors.Is(err, domain.ErrForbidden):
			writeError(w, r, h.log, http.StatusForbidden, err.Error(), err)
		default:
			writeError(w, r, h.log, http.StatusInternalServerError, "failed to delete wallet", err)
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
