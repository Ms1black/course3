# Проверяемый статус

Актуально на 04.11.2026. Foundation Y-001–Y-006 готов. Реализован пакет
Y-007–Y-009: атомарный owner bootstrap, Argon2id, web/native сессии, CSRF,
ротация/отзыв токенов, приватный приём PDF и согласие на AI. Пакет Y-007–Y-009 прошёл обязательные PostgreSQL и Keychain проверки CI
в [PR #2](https://github.com/Ms1black/course3/pull/2).

Схема БД сама по себе не означает готовность CRUD задач, PDF extraction, AI,
планировщика или клиентов. HTTP загрузка требует уже существующей задачи;
API создания задач будет в Y-010. SessionKit — модуль Keychain, не iOS-приложение.
Доверие TLS на реальном iPhone и device E2E остаются внешними проверками Y-021/Y-023.

01.11.2026: foundation-код разделён на сборку приложения, конфигурацию,
HTTP-адаптер, сервис готовности и PostgreSQL-инфраструктуру. Зависимости
передаются явно; направление импортов и правила бизнес-модулей описаны в
[architecture.md](architecture.md). Результаты проверки рефакторинга —
[verification.md](verification.md). Статусы бизнес-задач этим не меняются.

| ID | Реализация | Что ещё нужно для закрытия |
|---|---|---|
| Y-001 | **DONE**: структура, README, .gitignore, Makefile; исходники опубликованы, GitHub Private подтверждён API | `make help` и исключение локальных файлов проверены на Ubuntu/macOS в CI |
| Y-002 | **DONE**: Compose, healthchecks, volume, автоматические миграции | Стек проверен в GitHub CI; прежняя Windows-проверка использовала порт 18080 |
| Y-003 | **DONE**: up/down SQL базовых сущностей; составные FK | Проверены up → down → up, tenant FK, отрицательные оценки и интервалы. Запрет циклов зависимостей будет добавлен с task API |
| Y-004 | **DONE**: Go API, config, graceful shutdown, liveness/readiness | go test, vet, build успешны; healthz/readyz HTTP 200; отказ и таймаут БД покрыты unit tests |
| Y-005 | **DONE**: контракт реализованных маршрутов, Swagger, единые ошибки | Redocly lint: 0 ошибок, 1 style warning про `/swagger/`; доступ по HTTP проверен. Контракт business endpoints добавляется с реализацией |
| Y-006 | **DONE**: CI test/vet/race/format/build, contract lint, stack и migration up/down; main защищён обязательным `foundation`, включая администратора | Push и PR workflow успешны: [прогон PR](https://github.com/Ms1black/course3/actions/runs/41315382786). Ветка должна быть актуальна; force push и удаление запрещены |
| Y-007 | **DONE**: транзакционный bootstrap, UUID, Argon2id, лимит попыток | Конкурентный setup проверен на PostgreSQL: один успех, один отказ |
| Y-008 | **DONE**: cookie/Bearer, CSRF, guard, TTL, ротация, logout, Keychain package | PostgreSQL-интеграция и Keychain тест на macOS CI прошли; полный iOS/device test отдельно Y-021 |
| Y-009 | **DONE**: лимит PDF, сигнатура, UUID storage, ACL, согласие/отзыв | PostgreSQL/HTTP интеграция прошла; извлечение текста отдельно Y-013 |
| Y-010–Y-024 | Не реализованы | Task core → AI → planner → web/iOS → E2E |
| Y-025 | Request ID, таймауты, приватные логи, счётчики | Полные error/latency metrics и проверка всех будущих модулей |
| Y-026 | Не реализована | Бэкапы БД+файлов и реальный restore drill |
| Y-027 | Начальная CI и инструкции | Final CI, security gate, реальный device test |

Схема сохраняет исторические ссылки: удаление задач с work logs или schedule blocks требует будущей политики архивирования, а не каскадного уничтожения истории. Проверка tenant scoping HTTP и optimistic locking относится к следующему пакету. Сама схема не является реализацией этих возможностей.
