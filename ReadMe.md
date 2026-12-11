# Wallet Service API

REST API сервис на Go для управления пользователями и операциями с балансами кошельков (`DEPOSIT` / `WITHDRAW`) с защитой от гонок данных при высокой конкурентной нагрузке (1000+ RPS на один кошелек).

## Стек и архитектурные решения
* **Язык:** Go (чистая архитектура).
* **HTTP-роутер и логирование:** `go-chi/chi/v5`, JSON-логирование через стандартный `log/slog`, Graceful Shutdown и сквозная обработка `context.Context`.
* **База данных:** PostgreSQL 16 + `jackc/pgx/v5/pgxpool`. Все запросы к БД инкапсулированы в хранимых функциях и процедурах (`migrations/001_init.sql`).
* **Документация:** Swagger.

## (Docker Compose)

1. Убедитесь, что запущен Docker, и выполните в корне проекта:
   ```bash
   docker-compose up --build -d
   ```
2. После старта контейнеров сервис доступен по адресу `http://localhost:8080`, а интерактивная документация Swagger UI — по адресу:
   **`http://localhost:8080/swagger/index.html`**

## Основные эндпоинты
* `POST /api/v1/wallet` — пополнение (`DEPOSIT`) или списание (`WITHDRAW`) средств:
  ```json
  {
    "walletId": "550e8400-e29b-41d4-a716-446655440000",
    "operationType": "DEPOSIT",
    "amount": 1000
  }
  ```
* `GET /api/v1/wallets/{walletId}` — получение баланса кошелька по UUID.
* `POST /api/v1/wallets`, `GET /api/v1/wallets`, `DELETE /api/v1/wallets/{walletId}` — управление кошельками.
* `POST /api/v1/users`, `GET /api/v1/users`, `GET /api/v1/users/{id}`, `PUT /api/v1/users/{id}`, `DELETE /api/v1/users/{id}` — CRUD пользователей.

## Запуск тестов
Контейнер PostgreSQL проброшен на внешний порт `5433` (чтоб не было конфликта со стандартным локальным портом `5432`).
```bash
go test -v -race -count=1 ./...
```