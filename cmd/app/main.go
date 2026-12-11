package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "wallet-service/docs"
	"wallet-service/internal/config"
	"wallet-service/internal/repository"
	"wallet-service/internal/service"
	httptransport "wallet-service/internal/transport/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	httpSwagger "github.com/swaggo/http-swagger"
)

// @title                       Wallet Service API
// @version                     1.0
// @description                 REST API сервис для управления пользователями и балансами кошельков.
// @host                        localhost:8080
// @BasePath                    /api/v1
// @securityDefinitions.apikey  BearerAuth
// @in                          header
// @name                        Authorization
// @description                 Введите токен в формате: Bearer <ваш_JWT>
func main() {
	cfg, err := config.Load("config.env")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	log := setupLogger(cfg.LogLevel)
	log.Info("starting wallet service", slog.String("port", cfg.AppPort))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := repository.NewPostgresPool(ctx, cfg.DSN(), cfg.DBMaxConns)
	if err != nil {
		log.Error("failed to connect to database", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer pool.Close()
	log.Info("connected to postgresql")

	userRepo := repository.NewUserRepository(pool)
	walletRepo := repository.NewWalletRepository(pool)

	authService := service.NewAuthService(userRepo, cfg.JWTSecret)
	userService := service.NewUserService(userRepo)
	walletService := service.NewWalletService(walletRepo)

	authHandler := httptransport.NewAuthHandler(authService, log)
	userHandler := httptransport.NewUserHandler(userService, log)
	walletHandler := httptransport.NewWalletHandler(walletService, log)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(httptransport.LoggerMiddleware(log))
	r.Use(middleware.Recoverer)

	r.Get("/swagger/*", httpSwagger.WrapHandler)

	r.Route("/api/v1", func(r chi.Router) {
		// Публичные эндпоинты (регистрация, вход и чтение)
		authHandler.RegisterRoutes(r)
		userHandler.RegisterPublicRoutes(r)
		walletHandler.RegisterPublicRoutes(r)

		// Защищенные эндпоинты (требуют валидный JWT в заголовке Authorization)
		r.Group(func(r chi.Router) {
			r.Use(httptransport.AuthMiddleware(authService, log))
			userHandler.RegisterProtectedRoutes(r)
			walletHandler.RegisterProtectedRoutes(r)
		})
	})

	srv := &http.Server{
		Addr:         ":" + cfg.AppPort,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Info("http server is listening", slog.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server error", slog.String("error", err.Error()))
			stop()
		}
	}()

	<-ctx.Done()
	log.Info("shutting down gracefully...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("forced server shutdown", slog.String("error", err.Error()))
	}

	log.Info("server stopped")
}

func setupLogger(levelStr string) *slog.Logger {
	var level slog.Level
	switch strings.ToLower(levelStr) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
}
