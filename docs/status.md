# Проверяемый статус

Актуально на 24.11.2026. Foundation Y-001–Y-006 готов. Реализован пакет
Y-007–Y-009: атомарный owner bootstrap, Argon2id, web/native сессии, CSRF,
ротация/отзыв токенов, приватный приём PDF и согласие на AI. Пакет Y-007–Y-009 прошёл обязательные PostgreSQL и Keychain проверки CI
в [PR #2](https://github.com/Ms1black/course3/pull/2).

Реализован task core Y-010: CRUD задач/подзадач, категории, дедлайны, версии,
архивирование и граф без циклов. PostgreSQL/HTTP прогон прошёл в [PR #3](https://github.com/Ms1black/course3/pull/3).
HTTP загрузка PDF теперь связана с API создания задач. API строит и утверждает планы на 14 дней. Адаптер GigaChat ожидает проверки с ключом. Веб-клиент поддерживает задачи, проверку AI-черновика и расписание. iOS-клиент использует SessionKit и обращается к Go API.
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
| Y-003 | **DONE**: up/down SQL базовых сущностей; составные FK | Проверены up → down → up, tenant FK, отрицательные оценки и интервалы. Запрет циклов реализован и проверен в task-модуле Y-010 |
| Y-004 | **DONE**: Go API, config, graceful shutdown, liveness/readiness | go test, vet, build успешны; healthz/readyz HTTP 200; отказ и таймаут БД покрыты unit tests |
| Y-005 | **DONE**: контракт реализованных маршрутов, Swagger, единые ошибки | Redocly lint: 0 ошибок, 1 style warning про `/swagger/`; доступ по HTTP проверен. Контракт business endpoints добавляется с реализацией |
| Y-006 | **DONE**: CI test/vet/race/format/build, contract lint, stack и migration up/down; main защищён обязательным `foundation`, включая администратора | Push и PR workflow успешны: [прогон PR](https://github.com/Ms1black/course3/actions/runs/41315382786). Ветка должна быть актуальна; force push и удаление запрещены |
| Y-007 | **DONE**: транзакционный bootstrap, UUID, Argon2id, лимит попыток | Конкурентный setup проверен на PostgreSQL: один успех, один отказ |
| Y-008 | **DONE**: cookie/Bearer, CSRF, guard, TTL, ротация, logout, Keychain package | PostgreSQL-интеграция и Keychain тест на macOS CI прошли; полный iOS/device test отдельно Y-021 |
| Y-009 | **DONE**: лимит PDF, сигнатура, UUID storage, ACL, согласие/отзыв | PostgreSQL/HTTP интеграция прошла; извлечение текста отдельно Y-013 |
| Y-010 | **DONE**: CRUD задач/подзадач, If-Match/409, архивирование, зависимости | PostgreSQL/HTTP lifecycle, гонка версий, tenant scoping и сохранение истории прошли в CI |
| Y-011 | **DONE**: настройки, недельные правила и разовая занятость | PostgreSQL и CI прошли в [PR #4](https://github.com/Ms1black/course3/pull/4) |
| Y-012 | **DONE**: учёт времени, завершение и прогноз остатка | PostgreSQL и CI прошли в [PR #5](https://github.com/Ms1black/course3/pull/5) |
| Y-013 | **DONE**: локальное извлечение текста PDF | Текст, скан, повреждённый файл и архив проверены в [PR #6](https://github.com/Ms1black/course3/pull/6) |
| Y-014 | IN_PROGRESS: адаптер GigaChat, согласие, лимиты, таймаут и сохранение черновика | Ожидается реальный облачный запрос с ключом |
| Y-015 | **DONE**: проверка, правка и утверждение черновика | PostgreSQL и CI прошли в [PR #8](https://github.com/Ms1black/course3/pull/8). Живой облачный запрос остаётся проверкой Y-014 |
| Y-016 | **DONE**: свободные интервалы на 14 дней | Проверены DST в обе стороны, полночь и частичная минута занятости |
| Y-017 | **DONE**: расписание по зависимостям, дедлайнам и дневной ёмкости | При нехватке времени возвращаются незапланированные минуты и варианты изменения условий |
| Y-018 | **DONE**: предложения, diff, утверждение и перепланирование | Конкурентное подтверждение, история, изоляция владельцев и повторы проверены на PostgreSQL |
| Y-019 | **DONE**: веб-вход, создание владельца, сегодня, задачи, загрузка и проверка черновика | Сквозной тест Chromium с Go API и PostgreSQL. Ответ AI для проверки черновика задан фикстурой |
| Y-020 | **DONE**: календарь, подтверждение, перепланирование и офлайн-чтение | Проверены перезагрузка без сети, показ последней ревизии и очистка кэша при выходе |
| Y-021 | IN_PROGRESS: вход, задачи, подзадачи, учёт времени, PDF, AI-review и расписание в SwiftUI | Сборка для симулятора. Для приёмки нужен сквозной прогон с API на физическом iPhone iOS 18+ |
| Y-022–Y-024 | Не реализованы | iOS, EventKit, кэш и сквозные проверки |
| Y-025 | Request ID, таймауты, приватные логи, счётчики | Полные error/latency metrics и проверка всех будущих модулей |
| Y-026 | Не реализована | Бэкапы БД+файлов и реальный restore drill |
| Y-027 | Начальная CI и инструкции | Final CI, security gate, реальный device test |

DELETE архивирует задачи/подзадачи без уничтожения work logs и schedule blocks. В Y-010 добавлены HTTP tenant scoping и optimistic locking; актуальный план доступен через `GET /v1/plans/current`.
