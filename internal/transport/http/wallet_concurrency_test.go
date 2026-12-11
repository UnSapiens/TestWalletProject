package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"wallet-service/internal/domain"
	"wallet-service/internal/repository"
	"wallet-service/internal/service"
	httptransport "wallet-service/internal/transport/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestWalletConcurrency_1000Requests(t *testing.T) {
	dsn := "postgres://postgres:postgres@localhost:5433/wallet_db?sslmode=disable"
	ctx := context.Background()

	pool, err := repository.NewPostgresPool(ctx, dsn, 50)
	if err != nil {
		t.Skipf("Пропуск интеграционного теста: PostgreSQL недоступен (%v)", err)
	}
	defer pool.Close()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	userRepo := repository.NewUserRepository(pool)
	walletRepo := repository.NewWalletRepository(pool)

	authSvc := service.NewAuthService(userRepo, "test-jwt-secret")
	userSvc := service.NewUserService(userRepo)
	walletSvc := service.NewWalletService(walletRepo)

	authHandler := httptransport.NewAuthHandler(authSvc, logger)
	userHandler := httptransport.NewUserHandler(userSvc, logger)
	walletHandler := httptransport.NewWalletHandler(walletSvc, logger)

	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) {
		authHandler.RegisterRoutes(r)
		userHandler.RegisterPublicRoutes(r)
		walletHandler.RegisterPublicRoutes(r)

		r.Group(func(r chi.Router) {
			r.Use(httptransport.AuthMiddleware(authSvc, logger))
			userHandler.RegisterProtectedRoutes(r)
			walletHandler.RegisterProtectedRoutes(r)
		})
	})

	// 1. Регистрируем пользователя, получаем JWT и создаем кошелек с балансом 100 000
	email := fmt.Sprintf("load_%s@example.com", uuid.New().String())
	user, err := authSvc.Register(ctx, "Load Test User", email, "secret123")
	if err != nil {
		t.Fatalf("не удалось зарегистрировать пользователя: %v", err)
	}
	defer func() { _ = userSvc.Delete(ctx, user.ID) }()

	jwtToken, err := authSvc.Login(ctx, email, "secret123")
	if err != nil {
		t.Fatalf("не удалось получить JWT: %v", err)
	}

	initialBalance := int64(100_000)
	wallet, err := walletSvc.Create(ctx, user.ID, initialBalance)
	if err != nil {
		t.Fatalf("не удалось создать кошелек: %v", err)
	}
	defer func() { _ = walletSvc.Delete(ctx, user.ID, wallet.ID) }()

	// 2. Проверяем идемпотентность: два идентичных запроса с одним Idempotency-Key
	// должны изменить баланс только один раз (100000 + 500 = 100500).
	idempKey := uuid.New().String()
	for attempt := 0; attempt < 2; attempt++ {
		payload, _ := json.Marshal(domain.WalletOperation{
			WalletID:      wallet.ID,
			OperationType: domain.OperationDeposit,
			Amount:        500,
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+jwtToken)
		req.Header.Set("Idempotency-Key", idempKey)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("ожидался статус 200 при идемпотентном запросе, получен %d", rec.Code)
		}
	}

	// 3. Запускаем 1000 конкурентных HTTP-запросов одновременно по одному кошельку:
	// 500 пополнений по +100 и 500 списаний по -50.
	// Ожидаемый итоговый баланс: 100500 + (500 * 100) - (500 * 50) = 125500.
	const totalRequests = 1000
	var wg sync.WaitGroup
	var err50xCount atomic.Int64
	var otherErrCount atomic.Int64

	startCh := make(chan struct{})

	for i := 0; i < totalRequests; i++ {
		wg.Add(1)
		opType := domain.OperationDeposit
		amount := int64(100)
		if i%2 == 1 {
			opType = domain.OperationWithdraw
			amount = 50
		}

		go func(op domain.OperationType, amt int64) {
			defer wg.Done()
			<-startCh

			payload, _ := json.Marshal(domain.WalletOperation{
				WalletID:      wallet.ID,
				OperationType: op,
				Amount:        amt,
			})

			req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet", bytes.NewReader(payload))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+jwtToken)
			rec := httptest.NewRecorder()

			r.ServeHTTP(rec, req)

			if rec.Code >= 500 {
				err50xCount.Add(1)
			} else if rec.Code != http.StatusOK {
				otherErrCount.Add(1)
			}
		}(opType, amount)
	}

	close(startCh)
	wg.Wait()

	if err50xCount.Load() > 0 {
		t.Fatalf("ПРОВАЛ: получено %d ошибок 50x при конкурентной нагрузке", err50xCount.Load())
	}
	if otherErrCount.Load() > 0 {
		t.Fatalf("ПРОВАЛ: получено %d неожиданных ошибок", otherErrCount.Load())
	}

	// 4. Проверяем итоговый баланс через GET /api/v1/wallets/{WALLET_UUID}
	getReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/wallets/%s", wallet.ID), nil)
	getRec := httptest.NewRecorder()
	r.ServeHTTP(getRec, getReq)

	if getRec.Code != http.StatusOK {
		t.Fatalf("ожидался статус 200, получен %d", getRec.Code)
	}

	var updated domain.Wallet
	if err := json.NewDecoder(getRec.Body).Decode(&updated); err != nil {
		t.Fatalf("ошибка декодирования ответа: %v", err)
	}

	expectedBalance := int64(125_500)
	if updated.Balance != expectedBalance {
		t.Fatalf("ГОНКА ДАННЫХ: ожидался баланс %d, получен %d", expectedBalance, updated.Balance)
	}
}
