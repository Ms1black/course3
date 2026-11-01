# Y

Персональный планировщик. Исходное ТЗ: [Y_technical_spec.md](Y_technical_spec.md), задачи: [Y_backlog.csv](Y_backlog.csv).

Реализован первый foundation-пакет. Это ещё не работающий пользовательский планировщик: авторизация, задачи, AI, планирование и клиенты остаются в backlog. Проверяемый статус: [docs/status.md](docs/status.md).

Ручная приёмка первого задания: [чеклист Y-001](docs/checklist-y-001.md).
Приёмка foundation-пакета: [чеклист Y-001–Y-006](docs/checklist-foundation.md).
Правила дальнейшей работы с архитектурой закреплены в [AGENTS.md](AGENTS.md).

## Локальный запуск

Нужен запущенный Docker Desktop с Linux containers.

1. Скопировать `.env.example` в `infrastructure/.env`.
2. Задать `POSTGRES_PASSWORD`: случайная hex-строка (например, 32 байта). Пароль используется в URL, поэтому не вставляйте спецсимволы без URL-кодирования.
3. Выполнить из корня:

```sh
docker compose -f infrastructure/compose.yaml up -d --build
curl --fail http://localhost:8080/healthz
curl --fail http://localhost:8080/readyz
```

Swagger: http://localhost:8080/swagger/ (CSS/JS загружаются с unpkg, требуется интернет). PostgreSQL не публикуется на хост. API доступен только на loopback. Именованный volume сохраняется при `down`; `down -v` удаляет БД.

Если 8080 занят или зарезервирован Windows, задайте `API_PORT=18080` в `infrastructure/.env` и используйте этот порт в URL. В текущем окружении проверка выполняется на 18080.

## Разработка

Go 1.24+. В `apps/api`:

```sh
go mod download
go test -race ./...
go vet ./...
```

Для запуска API без Docker задать `DATABASE_URL` и выполнить из корня `go -C apps/api build -o ../../.tools/api.exe ./cmd/api`, затем `.tools/api.exe`. Контракт читается из `contracts/openapi.yaml` относительно текущей папки. По умолчанию API слушает `127.0.0.1:8080`.

`make help` показывает команды; в PowerShell без make используйте команды Docker и Go выше.
`make test` выполняет обычные Go-тесты, `make test-race` — race-проверку
с C-компилятором (также выполняется в Linux CI).

Миграции:

```sh
docker compose -f infrastructure/compose.yaml run --rm migrate up
# Откат удаляет данные! Только на одноразовой тестовой БД:
docker compose -f infrastructure/compose.yaml run --rm migrate down 1
```

## Структура

- `apps/api`: Go API, конфигурация, тесты, SQL-миграции.
- `contracts/openapi.yaml`: контракт реализованных маршрутов.
- `infrastructure/compose.yaml`: БД, последовательное применение миграций, API.
- `.github/workflows/ci.yaml`: форматирование, vet, race tests, сборка, OpenAPI lint, запуск стека и up/down миграций.
- `docs`: статус и эксплуатационные ограничения.

Архитектура бэкенда и правила добавления модулей: [docs/architecture.md](docs/architecture.md).
Внутри `apps/api` точка входа находится в `cmd/api`, сборка зависимостей —
в `internal/app`, HTTP — в `internal/transport/httpapi`, проверка готовности —
в `internal/health`, подключение PostgreSQL — в `internal/platform/postgres`.
Все переменные окружения читаются в `internal/config`; путь к контракту можно
переопределить через `OPENAPI_PATH`.

## Безопасность и следующие шаги

Не открывать API в LAN до реализации авторизации и доверенного TLS. `LOCAL_PORT_ONLY=true` разрешает служебные маршруты внутри контейнера: это допустимо только вместе с публикацией `127.0.0.1:8080:8080`. При изменении сетевой схемы убрать этот флаг; заголовки proxy не используются для определения локального доступа. Содержимое запросов, URL и ошибки драйвера БД не логируются.

Секреты, SDK и локальные данные исключены из Git. Репозиторий GitHub приватный.
Для `main` настроен обязательный check `foundation`: он проходит только после
успеха всех foundation jobs. Защита требует актуальности ветки, действует
на администратора и запрещает force push и удаление ветки.

Следующий пакет: атомарный owner bootstrap с Argon2id, сессии/CSRF и tenant-scoped CRUD. Для полного приёмочного прогона также нужны доступ к облачному AI, Mac/Xcode и iPhone iOS 18+. Ни mock AI, ни исходники SwiftUI не заменяют проверку на устройстве.
