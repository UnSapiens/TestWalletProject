# Wallet Service API

REST API сервис на Go для управления пользователями и кошельками (`DEPOSIT` / `WITHDRAW`) с JWT-аутентификацией, идемпотентностью запросов и защитой от гонок данных при высокой конкурентной нагрузке (1000+ RPS на один кошелек).

## Стек и архитектурные решения
* **Язык:** Go.
* **Аутентификация и авторизация:** Регистрация (`bcrypt`) и выдача JWT (`golang-jwt/jwt/v5`). Все операции изменения/удаления данных защищены `AuthMiddleware` и проверкой прав владения ресурсом.
* **Идемпотентность:** Поддержка заголовка `Idempotency-Key` в `POST /api/v1/wallet` внутри транзакции БД исключает повторное списание/зачисление средств при сетевых ретраях.
* **База данных:** PostgreSQL 16. Все запросы к БД инкапсулированы в хранимых функциях и процедурах.
* **Документация:** Интерактивный Swagger UI с поддержкой кнопки **Authorize** (`Bearer <token>`).

## Быстрый запуск (Docker Compose)

1. Запустите систему одной командой:
   ```bash
   docker-compose up --build -d
   ```
2. Сервис доступен по адресу `http://localhost:8080`, а Swagger UI — по адресу:
   **`http://localhost:8080/swagger/index.html`**

## Основные эндпоинты
* `POST /api/v1/auth/register` — регистрация нового пользователя (`name`, `email`, `password`).
* `POST /api/v1/auth/login` — аутентификация и получение JWT (`access_token`).
* `POST /api/v1/wallet` *(требует JWT, опциональный заголовок `Idempotency-Key`)* — пополнение (`DEPOSIT`) или списание (`WITHDRAW`) средств.
* `GET /api/v1/wallets/{walletId}` — получение баланса кошелька по UUID.
* `POST /api/v1/wallets`, `GET /api/v1/wallets`, `DELETE /api/v1/wallets/{walletId}` — управление кошельками.
* `GET /api/v1/users`, `GET /api/v1/users/{id}`, `PUT /api/v1/users/{id}`, `DELETE /api/v1/users/{id}` — управление пользователями.

## Запуск тестов
Контейнер PostgreSQL проброшен на внешний порт `5433` (во избежание конфликта с локальным PostgreSQL на `5432`). При поднятом `docker-compose` запустите юнит-тесты и конкурентный тест на 1000 запросов:
```bash
go test -v -race -count=1 ./...
```
