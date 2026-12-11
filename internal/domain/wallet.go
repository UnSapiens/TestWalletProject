package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

type OperationType string

const (
	OperationDeposit  OperationType = "DEPOSIT"
	OperationWithdraw OperationType = "WITHDRAW"
)

var (
	ErrWalletNotFound    = errors.New("wallet not found")
	ErrInsufficientFunds = errors.New("insufficient funds")
	ErrInvalidOperation  = errors.New("invalid operation type")
	ErrInvalidAmount     = errors.New("amount must be greater than zero")
	ErrForbidden         = errors.New("access to this wallet is forbidden")
)

type Wallet struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	Balance   int64     `json:"balance"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type WalletOperation struct {
	WalletID       uuid.UUID     `json:"walletId"`
	OperationType  OperationType `json:"operationType"`
	Amount         int64         `json:"amount"`
	IdempotencyKey string        `json:"-"`
}
