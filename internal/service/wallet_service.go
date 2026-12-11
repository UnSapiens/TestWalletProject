package service

import (
	"context"
	"fmt"
	"time"

	"wallet-service/internal/domain"

	"github.com/google/uuid"
)

type WalletRepository interface {
	Create(ctx context.Context, wallet *domain.Wallet) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Wallet, error)
	GetAll(ctx context.Context, limit, offset int) ([]domain.Wallet, error)
	Delete(ctx context.Context, id uuid.UUID) error
	RunInTx(ctx context.Context, walletID uuid.UUID, idempotencyKey string, fn func(wallet *domain.Wallet) (int64, error)) (*domain.Wallet, error)
}

type WalletService struct {
	repo WalletRepository
}

func NewWalletService(repo WalletRepository) *WalletService {
	return &WalletService{repo: repo}
}

func (s *WalletService) Create(ctx context.Context, userID uuid.UUID, initialBalance int64) (*domain.Wallet, error) {
	if initialBalance < 0 {
		return nil, fmt.Errorf("%w: initial balance cannot be negative", domain.ErrInvalidAmount)
	}

	now := time.Now().UTC()
	wallet := &domain.Wallet{
		ID:        uuid.New(),
		UserID:    userID,
		Balance:   initialBalance,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := s.repo.Create(ctx, wallet); err != nil {
		return nil, err
	}

	return wallet, nil
}

func (s *WalletService) GetByID(ctx context.Context, id uuid.UUID) (*domain.Wallet, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *WalletService) GetAll(ctx context.Context, limit, offset int) ([]domain.Wallet, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	return s.repo.GetAll(ctx, limit, offset)
}

func (s *WalletService) Delete(ctx context.Context, currentUserID, walletID uuid.UUID) error {
	w, err := s.repo.GetByID(ctx, walletID)
	if err != nil {
		return err
	}
	if w.UserID != currentUserID {
		return domain.ErrForbidden
	}

	return s.repo.Delete(ctx, walletID)
}

func (s *WalletService) ProcessOperation(ctx context.Context, currentUserID uuid.UUID, op domain.WalletOperation) (*domain.Wallet, error) {
	if op.Amount <= 0 {
		return nil, domain.ErrInvalidAmount
	}

	if op.OperationType != domain.OperationDeposit && op.OperationType != domain.OperationWithdraw {
		return nil, domain.ErrInvalidOperation
	}

	updatedWallet, err := s.repo.RunInTx(ctx, op.WalletID, op.IdempotencyKey, func(wallet *domain.Wallet) (int64, error) {
		if wallet.UserID != currentUserID {
			return 0, domain.ErrForbidden
		}

		switch op.OperationType {
		case domain.OperationDeposit:
			return wallet.Balance + op.Amount, nil

		case domain.OperationWithdraw:
			if wallet.Balance < op.Amount {
				return 0, domain.ErrInsufficientFunds
			}
			return wallet.Balance - op.Amount, nil

		default:
			return 0, domain.ErrInvalidOperation
		}
	})

	if err != nil {
		return nil, err
	}

	return updatedWallet, nil
}
