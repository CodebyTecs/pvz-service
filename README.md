# PVZ Service

Backend-сервис для ПВЗ (REST + gRPC + Prometheus) с clean architecture.

## Что реализовано

- REST API по `swagger.yaml` на порту `8080`
- Auth endpoints: `/dummyLogin`, `/register`, `/login`
- JWT HS256 авторизация и RBAC (`employee`, `moderator`)
- gRPC `GetPVZList` по `pvz.proto` на порту `3000`
- Prometheus метрики на `9000/metrics`
- PostgreSQL без ORM, миграции SQL
- Бизнес-правила приемки: одна активная приемка, LIFO удаление товара, закрытие приемки
- Unit-тесты service слоя и интеграционный тест сценария с 50 товарами
- OpenAPI codegen (`oapi-codegen`) + protobuf codegen (`protoc`)

## Архитектура

- `internal/domain` — сущности и доменные ошибки
- `internal/service` — бизнес-логика
- `internal/repository/postgres` — SQL доступ к данным
- `internal/transport/http` — сгенерированные OpenAPI DTO/контракты
- `internal/transport/httpserver` — реализация HTTP handlers
- `internal/transport/grpc` — реализация gRPC сервера
- `internal/observability` — метрики
- `cmd/pvz-service` — bootstrap приложения

## Запуск локально

```bash
docker compose up --build
```

Сервисы:

- REST: `http://localhost:8080`
- gRPC: `localhost:3000`
- Metrics: `http://localhost:9000/metrics`
- Postgres: `localhost:5432`

## Переменные окружения

- `HTTP_PORT` (default `8080`)
- `GRPC_PORT` (default `3000`)
- `METRICS_PORT` (default `9000`)
- `DB_DSN`
- `JWT_SECRET`
- `JWT_TTL` (default `24h`)
- `LOG_LEVEL`

## Команды

```bash
make generate
make test
make run
```

## Интеграционный тест

Требует доступную PostgreSQL базу:

```bash
TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/pvz?sslmode=disable' go test ./tests -run TestIntegrationReceptionFlow -v
```
