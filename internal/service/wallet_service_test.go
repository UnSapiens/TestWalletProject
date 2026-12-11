package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"wallet-service/internal/domain"
	"wallet-service/internal/service"

	"github.com/google/uuid"
)

type mockWalletRepo struct {
	wallets map[uuid.UUID]*domain.Wallet
}

func newMockWalletRepo() *mockWalletRepo {
	return &mockWalletRepo{
		wallets: make(map[uuid.UUID]*domain.Wallet),
	}
}

func (m *mockWalletRepo) Create(ctx context.Context, wallet *domain.Wallet) error {
	m.wallets[wallet.ID] = wallet
	return nil
}

func (m *mockWalletRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Wallet, error) {
	w, ok := m.wallets[id]
	if !ok {
		return nil, domain.ErrWalletNotFound
	}
	return w, nil
}

func (m *mockWalletRepo) GetAll(ctx context.Context, limit, offset int) ([]domain.Wallet, error) {
	res := make([]domain.Wallet, 0, len(m.wallets))
	for _, w := range m.wallets {
		res = append(res, *w)
	}
	return res, nil
}

func (m *mockWalletRepo) Delete(ctx context.Context, id uuid.UUID) error {
	if _, ok := m.wallets[id]; !ok {
		return domain.ErrWalletNotFound
	}
	delete(m.wallets, id)
	return nil
}

func (m *mockWalletRepo) RunInTx(
	ctx context.Context,
	walletID uuid.UUID,
	fn func(wallet *domain.Wallet) (int64, error),
) (*domain.Wallet, error) {
	w, ok := m.wallets[walletID]
	if !ok {
		return nil, domain.ErrWalletNotFound
	}

	newBalance, err := fn(w)
	if err != nil {
		return nil, err
	}

	w.Balance = newBalance
	w.UpdatedAt = time.Now().UTC()
	return w, nil
}

func TestWalletService_ProcessOperation(t *testing.T) {
	ctx := context.Background()
	walletID := uuid.New()
	userID := uuid.New()

	tests := []struct {
		name            string
		initialBalance  int64
		op              domain.WalletOperation
		expectedBalance int64
		expectedErr     error
	}{
		{
			name:           "Успешное пополнение (DEPOSIT)",
			initialBalance: 1000,
			op: domain.WalletOperation{
				WalletID:      walletID,
				OperationType: domain.OperationDeposit,
				Amount:        500,
			},
			expectedBalance: 1500,
			expectedErr:     nil,
		},
		{
			name:           "Успешное списание (WITHDRAW)",
			initialBalance: 1000,
			op: domain.WalletOperation{
				WalletID:      walletID,
				OperationType: domain.OperationWithdraw,
				Amount:        400,
			},
			expectedBalance: 600,
			expectedErr:     nil,
		},
		{
			name:           "Ошибка: недостаточно средств",
			initialBalance: 300,
			op: domain.WalletOperation{
				WalletID:      walletID,
				OperationType: domain.OperationWithdraw,
				Amount:        500,
			},
			expectedBalance: 300,
			expectedErr:     domain.ErrInsufficientFunds,
		},
		{
			name:           "Ошибка: отрицательная сумма",
			initialBalance: 1000,
			op: domain.WalletOperation{
				WalletID:      walletID,
				OperationType: domain.OperationDeposit,
				Amount:        -100,
			},
			expectedBalance: 1000,
			expectedErr:     domain.ErrInvalidAmount,
		},
		{
			name:           "Ошибка: неизвестный тип операции",
			initialBalance: 1000,
			op: domain.WalletOperation{
				WalletID:      walletID,
				OperationType: "TRANSFER",
				Amount:        100,
			},
			expectedBalance: 1000,
			expectedErr:     domain.ErrInvalidOperation,
		},
		{
			name:           "Ошибка: кошелек не найден",
			initialBalance: 1000,
			op: domain.WalletOperation{
				WalletID:      uuid.New(),
				OperationType: domain.OperationDeposit,
				Amount:        100,
			},
			expectedBalance: 1000,
			expectedErr:     domain.ErrWalletNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newMockWalletRepo()
			repo.wallets[walletID] = &domain.Wallet{
				ID:      walletID,
				UserID:  userID,
				Balance: tt.initialBalance,
			}

			svc := service.NewWalletService(repo)
			res, err := svc.ProcessOperation(ctx, tt.op)

			if !errors.Is(err, tt.expectedErr) {
				t.Fatalf("expected error %v, got %v", tt.expectedErr, err)
			}

			if tt.expectedErr == nil && res.Balance != tt.expectedBalance {
				t.Errorf("expected balance %d, got %d", tt.expectedBalance, res.Balance)
			}
		})
	}
}
