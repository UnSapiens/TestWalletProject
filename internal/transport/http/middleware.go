package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

type ErrorResponse struct {
	Error string `json:"error"`
}

func LoggerMiddleware(log *slog.Logger) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			next.ServeHTTP(ww, r)

			duration := time.Since(start)
			reqID := middleware.GetReqID(r.Context())

			attrs := []any{
				slog.String("request_id", reqID),
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", ww.Status()),
				slog.Duration("duration", duration),
				slog.String("remote_addr", r.RemoteAddr),
			}

			if errors.Is(r.Context().Err(), context.Canceled) {
				log.WarnContext(r.Context(), "request canceled by client", attrs...)
				return
			}

			if ww.Status() >= 500 {
				log.ErrorContext(r.Context(), "http request failed", attrs...)
			} else {
				log.InfoContext(r.Context(), "http request completed", attrs...)
			}
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if data != nil {
		_ = json.NewEncoder(w).Encode(data)
	}
}

func writeError(w http.ResponseWriter, r *http.Request, log *slog.Logger, status int, msg string, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}

	if errors.Is(err, context.DeadlineExceeded) {
		log.WarnContext(r.Context(), "request timeout exceeded", slog.String("error", err.Error()))
		writeJSON(w, http.StatusGatewayTimeout, ErrorResponse{Error: "request timeout"})
		return
	}

	if status >= 500 && err != nil {
		log.ErrorContext(r.Context(), msg,
			slog.String("request_id", middleware.GetReqID(r.Context())),
			slog.String("error", err.Error()),
		)
	}

	writeJSON(w, status, ErrorResponse{Error: msg})
}
