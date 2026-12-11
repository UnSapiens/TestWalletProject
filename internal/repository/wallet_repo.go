package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"wallet-service/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type WalletRepository struct {
	pool *pgxpool.Pool
}

func NewWalletRepository(pool *pgxpool.Pool) *WalletRepository {
	return &WalletRepository{pool: pool}
}

func (r *WalletRepository) Create(ctx context.Context, wallet *domain.Wallet) error {
	query := `CALL sp_wallet_create($1, $2, $3, $4, $5)`

	_, err := r.pool.Exec(ctx, query, wallet.ID, wallet.UserID, wallet.Balance, wallet.CreatedAt, wallet.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return domain.ErrUserNotFound
		}
		return fmt.Errorf("failed to call sp_wallet_create: %w", err)
	}

	return nil
}

func (r *WalletRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Wallet, error) {
	query := `SELECT id, user_id, balance, created_at, updated_at FROM fn_wallet_get_by_id($1)`

	var w domain.Wallet
	err := r.pool.QueryRow(ctx, query, id).Scan(&w.ID, &w.UserID, &w.Balance, &w.CreatedAt, &w.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrWalletNotFound
		}
		return nil, fmt.Errorf("failed to call fn_wallet_get_by_id: %w", err)
	}

	return &w, nil
}

func (r *WalletRepository) GetAll(ctx context.Context, limit, offset int) ([]domain.Wallet, error) {
	query := `SELECT id, user_id, balance, created_at, updated_at FROM fn_wallet_get_all($1, $2)`

	rows, err := r.pool.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to call fn_wallet_get_all: %w", err)
	}
	defer rows.Close()

	wallets := make([]domain.Wallet, 0)
	for rows.Next() {
		var w domain.Wallet
		if err := rows.Scan(&w.ID, &w.UserID, &w.Balance, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan wallet row: %w", err)
		}
		wallets = append(wallets, w)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating wallet rows: %w", err)
	}

	return wallets, nil
}

func (r *WalletRepository) Delete(ctx context.Context, id uuid.UUID) error {
	query := `SELECT fn_wallet_delete($1)`

	var rowsAffected int
	err := r.pool.QueryRow(ctx, query, id).Scan(&rowsAffected)
	if err != nil {
		return fmt.Errorf("failed to call fn_wallet_delete: %w", err)
	}

	if rowsAffected == 0 {
		return domain.ErrWalletNotFound
	}

	return nil
}

// RunInTx открывает транзакцию, блокирует строку кошелька через fn_wallet_get_for_update,
// передает текущий кошелек в callback-функцию бизнес-логики (в Go) и сохраняет новый баланс.
func (r *WalletRepository) RunInTx(
	ctx context.Context,
	walletID uuid.UUID,
	fn func(wallet *domain.Wallet) (int64, error),
) (*domain.Wallet, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var w domain.Wallet
	queryGet := `SELECT id, user_id, balance, created_at, updated_at FROM fn_wallet_get_for_update($1)`
	err = tx.QueryRow(ctx, queryGet, walletID).Scan(&w.ID, &w.UserID, &w.Balance, &w.CreatedAt, &w.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrWalletNotFound
		}
		return nil, fmt.Errorf("failed to call fn_wallet_get_for_update: %w", err)
	}

	newBalance, err := fn(&w)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	var rowsAffected int
	queryUpdate := `SELECT fn_wallet_update_balance($1, $2, $3)`
	err = tx.QueryRow(ctx, queryUpdate, walletID, newBalance, now).Scan(&rowsAffected)
	if err != nil {
		return nil, fmt.Errorf("failed to call fn_wallet_update_balance: %w", err)
	}

	if rowsAffected == 0 {
		return nil, domain.ErrWalletNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	w.Balance = newBalance
	w.UpdatedAt = now
	return &w, nil
}
