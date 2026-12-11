package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"wallet-service/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgerrcode"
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
		if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.ForeignKeyViolation {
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

func (r *WalletRepository) RunInTx(
	ctx context.Context,
	walletID uuid.UUID,
	idempotencyKey string,
	fn func(wallet *domain.Wallet) (int64, error),
) (*domain.Wallet, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	// 1. Блокируем строку кошелька (если параллельно придут 2 запроса с одним Idempotency-Key,
	// второй подождет завершения первого и сразу увидит сохраненный результат)
	var w domain.Wallet
	queryGet := `SELECT id, user_id, balance, created_at, updated_at FROM fn_wallet_get_for_update($1)`
	err = tx.QueryRow(ctx, queryGet, walletID).Scan(&w.ID, &w.UserID, &w.Balance, &w.CreatedAt, &w.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrWalletNotFound
		}
		return nil, fmt.Errorf("failed to call fn_wallet_get_for_update: %w", err)
	}

	// 2. Если передан Idempotency-Key, проверяем, не была ли эта операция уже выполнена
	if idempotencyKey != "" {
		var savedJSON []byte
		err := tx.QueryRow(ctx, `SELECT fn_idempotency_get($1)`, idempotencyKey).Scan(&savedJSON)
		if err != nil {
			return nil, fmt.Errorf("failed to call fn_idempotency_get: %w", err)
		}
		if len(savedJSON) > 0 {
			var cachedWallet domain.Wallet
			if err := json.Unmarshal(savedJSON, &cachedWallet); err != nil {
				return nil, fmt.Errorf("failed to unmarshal cached response: %w", err)
			}
			return &cachedWallet, nil
		}
	}

	// 3. Выполняем бизнес-логику в Go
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

	w.Balance = newBalance
	w.UpdatedAt = now

	// 4. Сохраняем результат по ключу идемпотентности в той же транзакции
	if idempotencyKey != "" {
		respBytes, err := json.Marshal(&w)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal response for idempotency: %w", err)
		}
		_, err = tx.Exec(ctx, `CALL sp_idempotency_save($1, $2, $3, $4)`, idempotencyKey, walletID, respBytes, now)
		if err != nil {
			return nil, fmt.Errorf("failed to call sp_idempotency_save: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return &w, nil
}
