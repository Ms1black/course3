# Проверяемый статус

Статусы исходного backlog не заменены на «готово»: закрытие требует всех критериев, включая внешние проверки.

01.11.2026: foundation-код разделён на сборку приложения, конфигурацию,
HTTP-адаптер, сервис готовности и PostgreSQL-инфраструктуру. Зависимости
передаются явно; направление импортов и правила бизнес-модулей описаны в
[architecture.md](architecture.md). Результаты проверки рефакторинга —
[verification.md](verification.md). Статусы бизнес-задач этим не меняются.

| ID | Реализация | Что ещё нужно для закрытия |
|---|---|---|
| Y-001 | **DONE**: структура, README, .gitignore, Makefile; исходники опубликованы, GitHub Private подтверждён API | `make help` и исключение локальных файлов проверены на Ubuntu/macOS в CI |
| Y-002 | **DONE**: Compose, healthchecks, volume, автоматические миграции | Проверено на порту 18080; 8080 зарезервирован/недоступен в текущей Windows |
| Y-003 | **DONE**: up/down SQL базовых сущностей; составные FK | Проверены up → down → up, tenant FK, отрицательные оценки и интервалы. Запрет циклов зависимостей будет добавлен с task API |
| Y-004 | **DONE**: Go API, config, graceful shutdown, liveness/readiness | go test, vet, build успешны; healthz/readyz HTTP 200; отказ и таймаут БД покрыты unit tests |
| Y-005 | **DONE**: контракт реализованных маршрутов, Swagger, единые ошибки | Redocly lint: 0 ошибок, 1 style warning про `/swagger/`; доступ по HTTP проверен. Контракт business endpoints добавляется с реализацией |
| Y-006 | **DONE**: CI test/vet/race/format/build, contract lint, stack и migration up/down; main защищён обязательным `foundation`, включая администратора | Push и PR workflow успешны: [прогон PR](https://github.com/Ms1black/course3/actions/runs/41315382786). Ветка должна быть актуальна; force push и удаление запрещены |
| Y-007–Y-024 | Не реализованы | Identity → task core → AI → planner → web/iOS → E2E |
| Y-025 | Request ID, таймауты, приватные логи, счётчики | Полные error/latency metrics и проверка всех будущих модулей |
| Y-026 | Не реализована | Бэкапы БД+файлов и реальный restore drill |
| Y-027 | Начальная CI и инструкции | Final CI, security gate, реальный device test |

Схема сохраняет исторические ссылки: удаление задач с work logs или schedule blocks требует будущей политики архивирования, а не каскадного уничтожения истории. Проверка tenant scoping HTTP и optimistic locking относится к следующему пакету. Сама схема не является реализацией этих возможностей.
