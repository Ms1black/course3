# Y

Персональный планировщик. Исходное ТЗ: [Y_technical_spec.md](Y_technical_spec.md), задачи: [Y_backlog.csv](Y_backlog.csv).

Реализованы foundation, owner setup, сессии, задачи/подзадачи и безопасный приём PDF. Это ещё не работающий пользовательский планировщик: AI, планирование и полноценные клиенты остаются в backlog. Проверяемый статус: [docs/status.md](docs/status.md).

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

Не открывать API в LAN без доверенного TLS. `LOCAL_PORT_ONLY=true` разрешает служебные маршруты внутри контейнера: это допустимо только вместе с публикацией `127.0.0.1:8080:8080`. При изменении сетевой схемы убрать этот флаг; заголовки proxy не используются для определения локального доступа. Содержимое запросов, URL и ошибки драйвера БД не логируются.

Секреты, SDK и локальные данные исключены из Git. Репозиторий GitHub приватный.
Для `main` настроен обязательный check `foundation`: он проходит только после
успеха всех foundation jobs. Защита требует актуальности ветки, действует
на администратора и запрещает force push и удаление ветки.

Следующий пакет: доступность (Y-011) и work logs (Y-012). Для полного приёмочного прогона также нужны доступ к облачному AI, Mac/Xcode и iPhone iOS 18+. Ни mock AI, ни исходники SwiftUI не заменяют проверку на устройстве.

## Identity и файлы

Контракт маршрутов — `contracts/openapi.yaml`. Установка владельца:
`POST /v1/setup/owner` с JSON `email` и `password` (12–1024 байт), только локально.
Повторная установка возвращает 409. Пароли хэшируются Argon2id (64 MiB, t=3, p=1).
Setup и login совместно ограничены 10 попытками в минуту на процесс.

`POST /v1/auth/login`: `email`, `password`, `client` (`web` или `native`).
Native получает `access_token`; последующие запросы используют `Authorization: Bearer …`.
Web получает Secure HttpOnly SameSite=Strict cookie и `csrf_token`. Для web login
обязателен `Origin`, равный `WEB_ORIGIN`; для последующих мутаций нужны этот Origin
и `X-CSRF-Token`. `GET /v1/me` возвращает владельца и CSRF для web.
`POST /v1/auth/refresh` заменяет токен, `POST /v1/auth/logout` отзывает его.
Срок сессии задаёт `SESSION_TTL` (24h по умолчанию). Native-клиент должен сохранять
новый токен в `apps/ios/SessionKit` после login/refresh и удалять после logout.
При ошибке сохранения после refresh нужно повторно войти, не возвращать старый токен.

Для web нужен HTTPS: при прямом запуске задайте `TLS_CERT_FILE`, `TLS_KEY_FILE`,
`HTTP_ADDR` и `WEB_ORIGIN` с доверенным сертификатом. Compose по умолчанию остаётся
loopback HTTP для native/curl-проверок; Secure cookie не ослабляется. Не публикуйте
этот порт в LAN. Настройка доверия на iPhone и полноценный клиент — Y-021/Y-023.

`POST /v1/tasks/{task}/documents` принимает ровно одну multipart-часть `file`,
`Content-Type: application/pdf`. Задача должна существовать и принадлежать сессии;
задача создаётся через `POST /v1/tasks`. По умолчанию максимум 10 MiB (`MAX_UPLOAD_BYTES`).
`GET /v1/documents/{id}` возвращает PDF как attachment только владельцу.
Файлы сохраняются в `FILES_DIR` (Compose: отдельный volume `documents`).
PDF-сигнатура проверяется при приёме; извлечение текста и проверка содержимого — Y-013.
`GET/PUT /v1/consent/ai`, JSON `{"allowed":true|false}`, читает/меняет согласие.
Загрузка не передаёт файл в AI; внешнего AI-адаптера пока нет.

Проверки: `go test ./...` в `apps/api`; PostgreSQL-интеграция дополнительно требует
`TEST_DATABASE_URL` на одноразовую БД, создаёт и удаляет собственную схему.
`swift test` в `apps/ios/SessionKit` проверяет Keychain на macOS.
Обязательный check `foundation` включает PostgreSQL-интеграцию и native-keychain.

## Задачи и подзадачи

`POST /v1/tasks` создаёт задачу (`title`, опционально `description`, `category`,
`priority` 0–5, `due_at` RFC3339). `GET /v1/tasks` возвращает список с фильтрами
`status`, `category`, `limit` (1–100, по умолчанию 50) и `offset`.
`GET /v1/tasks/{task}` возвращает детали, подзадачи, `version` и заголовок `ETag`.

Для `PATCH/DELETE /v1/tasks/{task}`, `POST /v1/tasks/{task}/subtasks` и
`PATCH/DELETE /v1/subtasks/{subtask}` обязателен `If-Match: "N"`, где N — последняя
версия родительской задачи. Устаревшая версия даёт 409; отсутствие/ошибка заголовка
даёт 422. Любая правка подзадачи тоже увеличивает родительскую версию.
После 409 перечитайте задачу и явно примените нужную правку к свежей версии.
`PATCH` меняет только переданные поля, `due_at: null` снимает дедлайн.

Создание подзадачи требует `title` и `estimated_minutes` (5–525600), принимает
`splittable`, `position`, `prerequisite_ids`. Максимум 200 активных подзадач.
`GET /v1/tasks/{task}/subtasks` и `GET /v1/subtasks/{subtask}` читают их состояние.
Граф ограничен одной задачей; циклы, дубли и чужие предпосылки отклоняются.
`status: done` обнуляет остаток подзадачи. Зависимая работа начинается только
после завершения предпосылок; задача завершается, когда все подзадачи завершены
или отменены. Для правки подзадач завершённую/отменённую задачу сначала переоткройте.

DELETE архивирует записи и скрывает их из API, сохраняя историю и физические
файлы. Документы архивной задачи недоступны; постоянное удаление/восстановление
архива ещё не реализованы. Откат миграции 3 при наличии архивных строк запрещён.

После загрузки PDF вызовите POST /v1/documents/{document}/parse. Ответ содержит parse_status и text. Для запуска вне Docker установите pdftotext (Poppler) в PATH. Docker-образ уже содержит утилиту. Прежние загрузки доступны через тот же маршрут.

Для GigaChat заполните GIGACHAT_AUTH_KEY в infrastructure/.env и пересоздайте контейнер API. GIGACHAT_SCOPE по умолчанию GIGACHAT_API_PERS, модель задаётся GIGACHAT_MODEL. Среда API должна доверять цепочкам сертификатов обоих адресов GigaChat. После выдачи согласия через PUT /v1/consent/ai отправьте POST /v1/tasks/{task}/analyses с {} для текста задачи или {"document_id":"…"} для уже разобранного PDF. Возвращается текстовый черновик. Отправка может расходовать квоту провайдера.

Черновик доступен через GET /v1/analyses/{id}. Ответ содержит valid, draft, version и task_version. Для правки отправьте PATCH с If-Match (версия анализа в кавычках) и {"subtasks":[{"title":"Прочитать главу","estimated_minutes":30}]}. Для утверждения отправьте POST /v1/analyses/{id}/approve с новой версией анализа в If-Match и текущей task_version в JSON. Утверждение добавляет подзадачи и сохраняет существующие.

### Локальный веб-клиент

Запустите API и PostgreSQL по инструкции выше. Для веб-клиента нужны Node.js 22.12+ и доверенный браузером TLS-сертификат для `localhost`. В `apps/web` выполните:

```sh
npm ci
npm run build
WEB_CERT=/path/to/localhost.pem WEB_KEY=/path/to/localhost.key npm run preview
```

Откройте `https://localhost:8443`. Веб-сервер слушает loopback и проксирует `/v1` на локальный API на порту 8080. Адрес страницы должен совпадать с `WEB_ORIGIN` бэкенда. Для разработки есть `npm run dev` с теми же переменными сертификата. Офлайн-перезагрузка работает в production-сборке после первого посещения онлайн. При выходе сохранённый на этом устройстве план удаляется.
