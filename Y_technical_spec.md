# Y — техническое задание и план разработки

**Версия документа:** 1.0 · **Дата:** 31.10.2026 · **Статус:** согласованная базовая спецификация, открытые решения отмечены отдельно.

## 1. Цель и границы

Y — персональный планировщик для студента с задачами из текста и учебных документов, AI-декомпозицией, оценкой времени, построением выполнимого расписания с отдыхом, учётом прогресса и календарём Apple. Цель — снижать откладывание задач и сохранять время для спорта, поездок и отдыха.

**Приоритет релиза:** к 03.11.2026 — контрольный end-to-end прототип; затем доведение до ежедневно используемого защищённого продукта (quality-first). Дата 03.11 гибкая. Нельзя объявлять прототип production-ready без критериев приёмки.

**MVP P0:** настройка владельца, локальное сохранение задач, текстовый ввод/PDF с текстовым слоем, реальная облачная AI-декомпозиция при согласии, редактирование результата, оценки времени, учёт регулярной/разовой занятости, алгоритмическое расписание, утверждение и сохранение, минимум ручной учёт фактического времени, веб и iOS основные сценарии, экспорт утверждённых событий в Apple Calendar, базовый offline read-only cache.

**Последующие релизы:** DOCX и OCR изображений, аналитика, heatmap, стрики, награды, финансы/питание/привычки, продвинутые модели оценки и расширенные уведомления. В контрактах предусмотреть расширение, но не реализовывать заранее.

**Не делаем:** микросервисы, публичную регистрацию, организации/роли, двусторонний импорт Apple Calendar, самовольное изменение календаря, полноценную офлайн-запись, публичный сервер.

## 2. Условия

Один владелец, но обычная таблица `users`, UUID и полный tenant scoping. Первый владелец создаётся один раз через атомарный bootstrap; после этого открытая регистрация выключена. Приложение работает на локальном сервере в LAN; iPhone и Mac должны иметь защищённое TLS-соединение и пройти аутентификацию. Без готового доверенного TLS нельзя передавать логин/токены по открытой LAN. iOS 18+, Xcode установлен. Go backend, PostgreSQL, React + Vite + TS, SwiftUI, Docker Compose, Swagger/OpenAPI, private GitHub, GitHub Actions CI.

## 3. Структура системы

`apps/api` — модульный монолит Go (`auth`, `users`, `tasks`, `documents`, `ai`, `availability`, `planner`, `calendar`, `activity`), `apps/web` — React/Vite, `apps/ios` — SwiftUI, `contracts/openapi.yaml`, `infrastructure/compose.yaml`, `docs/`, `.github/workflows/`.

UI не содержит правил планирования. Backend — единый источник истины. AI предлагает содержимое и примерные оценки, но не устанавливает фактическое расписание. Детерминированный планировщик обязан проверять ограничения. На iOS EventKit применяет **только подтверждённые** изменения. Для обновления уже созданных событий надо спроектировать нужные права доступа и хранение календарных идентификаторов; при write-only доступе нельзя предполагать возможность чтения/редактирования уже существующих событий.

## 4. Основные сущности

- `users(id uuid pk, email unique, password_hash, created_at)`
- `user_preferences(user_id pk, timezone, day_max_minutes, buffer_minutes, default_min_block=5, quiet_hours, consent_ai, ...)`
- `sessions(id, user_id, token_hash, expires_at, revoked_at, ...)`
- `tasks(id, user_id, title, description, category, due_at, priority, status, version, created_at, updated_at)`
- `subtasks(id, task_id, title, estimated_minutes, remaining_minutes, splittable, status, position)`
- `subtask_dependencies(subtask_id, prerequisite_id)` — запрет циклов
- `documents(id, user_id, task_id, filename_display, storage_key, media_type, size_bytes, sha256, parse_status)`
- `ai_analyses(id, user_id, task_id, model_id, schema_version, status, result_json, consent_at, created_at)`
- `availability_rules(id, user_id, recurrence_rule, start_local, end_local, timezone, type)`
- `busy_blocks(id, user_id, start_at, end_at, type, protected)`
- `plan_revisions(id, user_id, status, based_on_version, created_at, approved_at)`
- `schedule_blocks(id, user_id, revision_id, subtask_id, start_at, end_at, status)`
- `work_logs(id, user_id, subtask_id, duration_minutes, created_at, context)`
- `calendar_links(id, user_id, schedule_block_id, event_identifier, calendar_identifier, sync_status, last_applied_hash)`
- `backup_runs` и/или метаданные резервного копирования.

Все FK, индексы по `user_id`, времени и дедлайнам; согласованные ограничения БД. Данные о времени в UTC, пользовательские рекуррентные правила с локальной временной зоной IANA; единая конвенция для времени `[start, end)`.

## 5. Инварианты планировщика

1. Два утверждённых блока не пересекаются между собой и с защищённой занятостью/сном/спортом.
2. Рабочая сессия >= 5 минут (кроме специальных явных исключений). Нельзя делить неделимые подзадачи.
3. Дневной лимит и обязательный резерв не нарушаются молча.
4. Зависимая работа начинается после выполнения предпосылок. Для частичного параллелизма нужны явные правила.
5. Сумма запланированного будущего времени не больше остатка `remaining_minutes` с учётом требуемых округлений.
6. Блок до дедлайна; при невозможности вернуть `INFEASIBLE` и предложить изменение условий, а не скрывать проблему.
7. Перепланирование не переписывает прошлые `work_logs` или одобренные предыдущие версии; будущие изменения образуют новую `plan_revision`.
8. Calendar export/update требует отдельного подтверждения; идемпотентные операции исключают дубли; ошибки синхронизации видимы.
9. Версионирование/транзакции исключают тихую потерю правок между вебом и iOS.
10. AI-результат всегда считается недоверенным: schema validation, пользовательская правка, проверка невыполнимых временных оценок.

## 6. Алгоритм планирования v1

1. Загрузить snapshot задач/подзадач/настроек/занятости; проверить корректность и отсутствие циклов.
2. Построить свободные интервалы на 14 дней, вычесть пары, спорт, сон, поездки, хакатоны и заранее заданные рабочие блоки. Учитывать DST и часовой пояс.
3. Сформировать доступные подзадачи и приоритеты по дедлайну, риску неуспевания, важности, энергии и стоимости переключения.
4. Размещать блоки не менее 5 минут с лимитами по дню и буфером, соблюдая зависимости.
5. Валидировать инварианты. При недостатке времени вернуть оценку дефицита минут и 1–3 альтернативы, требующие выбора пользователя.
6. Сохранить proposal; после approval атомарно создать revision и рабочие блоки. Никаких побочных действий в Apple Calendar без подтверждения.
7. По фактическому времени обновить статистику с ограниченным коэффициентом адаптации и минимальным числом наблюдений; аномалии не должны резко менять модель.

Пропущенные задачи, болезнь и хакатон добавляют `busy_blocks` / `disruption`, создают новый proposal, показывают diff и не применяются без согласия.

## 7. API-контракт v1 (эскиз)

- `POST /v1/setup/owner`, `POST /v1/auth/login`, `POST /v1/auth/logout`, `GET /v1/me`
- `GET/POST /v1/tasks`, `GET/PATCH/DELETE /v1/tasks/{id}`
- `GET/POST /v1/tasks/{id}/subtasks`, `PATCH /v1/subtasks/{id}`
- `POST /v1/tasks/{id}/documents` (multipart), `POST /v1/tasks/{id}/analyses`, `GET /v1/analyses/{id}`, `POST /v1/analyses/{id}/approve`
- `GET/PUT /v1/preferences`, `GET/POST /v1/availability-rules`, `GET/POST /v1/busy-blocks`
- `POST /v1/plans/proposals`, `GET /v1/plans/proposals/{id}`, `POST /v1/plans/proposals/{id}/approve`, `GET /v1/plans/current`
- `POST /v1/work-logs`, `POST /v1/replans/proposals`, `POST /v1/replans/proposals/{id}/approve`
- `POST /v1/calendar-exports` (payload/manifest for iOS EventKit), `POST /v1/calendar-sync-results`
- `/healthz`, `/readyz`, `/metrics` (локально/защитить); `/swagger/` не открыт извне.

Формат ошибок `{code,message,details,request_id}`; `422` — валидация, `401/403` — доступ, `409` — конфликт версии, `429` — лимит, `503` — AI недоступен. OpenAPI — источник истины для обоих клиентов.

## 8. Приватность и безопасность

- Сервер не слушает публичную сеть по умолчанию. Для iPhone только доверенное TLS в LAN (настройка доверия к сертификату) или защищённый туннель. Не использовать ATS exceptions как постоянный обход.
- Веб cookie HttpOnly/Secure/SameSite с CSRF-защитой для state-changing операций. Нативный клиент хранит токены в Keychain, использует безопасную смену и отзыв токенов.
- Пароли — Argon2id, rate limit логина, атомарный owner bootstrap, никакого захардкоженного пользователя.
- Документы — локальное хранение вне web root; UUID storage keys, signature check, size limits, per-user access checks, очистка временных файлов.
- Отправка AI по постоянному consent с возможностью отзыва; передача только извлечённого необходимого текста; документ/промпты исключены из логов. Постоянное согласие НЕ означает гарантии конфиденциальности у внешнего провайдера, особенно free tier.
- Облачный API обязателен для полноценного AI-сценария. При отсутствии допустимого бесплатного API AI-функция помечается блокированной, а ручной ввод продолжает работать; не выдавать mock за AI.
- Локальные бэкапы БД и документов, проверка восстановления. Маскирование/минимизация ошибок и метрик.

## 9. UX и функциональные состояния

SwiftUI: 3 вкладки «Сегодня», «Задачи», «Календарь». Настройки и AI-review — модальные экраны. Web: соответствующие маршруты `/today`, `/tasks`, `/calendar`, `/settings`; `/tasks/:id`. Быстрый ввод и крупные кнопки, насыщенные акценты, системный Dynamic Type, свайпы как необязательные ускорители. User flow: create → upload → analyze → edit → plan → approve → sync → work log. Обязательные состояния: loading, empty, offline cached, AI unavailable, invalid parse, no slots, conflicting revision, calendar denied, calendar write failure, sync pending.

## 10. Критерии готовности

- Непрерывный путь: логин → задача → PDF → реальный AI → пользовательское утверждение → план → запись в БД → iOS Apple Calendar.
- Изменения через веб видны после синхронизации на iPhone и наоборот; кэш доступен read-only без сети.
- Не нарушены ограничения и зависимости; непомещающийся план сообщает об ошибке.
- Форс-мажор перестраивает только будущую часть после подтверждения.
- Секреты не лежат в Git; нет логов документов; unauthorized доступ запрещён.
- CI зелёный; критические автотесты проходят; iOS запущен на iPhone; бэкап восстановлен.

## 11. Оценки, контрольные точки и изменение объёма

Базовая оценка задач: **171 часов** без масштабного перепроектирования; резерв 20–30% = **205–222 часов** суммарно. При 5–8 ч/день это ориентировочно **26–44 рабочих дней**. Оценки — плановые, зависят от проверки настоящего AI, доверенного TLS и EventKit.

**03.11 контрольный прототип (stretch, не обещание):** локальный Go API, PostgreSQL, Swagger, пользователь, текстовая задача/PDF, реальный AI-анализ, ручное подтверждение, базовый планировщик и минимальный веб-клиент. iOS с полным feature parity и безопасная календарная интеграция — следующая контрольная точка; их нельзя считать готовыми без device test.

**Gate A — foundation:** Compose, migrations, health, Swagger, CI.
**Gate B — vertical slice:** owner login → task → AI → plan approval → DB.
**Gate C — clients:** web + iOS + EventKit + offline read-only.
**Gate D — daily use:** full acceptance checks, restore drill, secure LAN, graceful errors.

## 12. Исполнимый backlog

| ID | Задача | Часы | Зависимости | Критерий приёмки |
|---|---|---:|---|---|
| Y-001 | Создать private monorepo, README, .gitignore, Makefile | 2 | — | make help; secrets не коммитятся |
| Y-002 | Docker Compose: PostgreSQL, API, healthchecks, volumes | 3 | Y-001 | docker compose up -d запускает DB и API; healthchecks зелёные |
| Y-003 | Миграции и schema.sql базовых сущностей | 5 | Y-002 | up/down на пустой БД; внешние ключи и user_id |
| Y-004 | Go API каркас, конфиг, graceful shutdown, healthz/readyz | 4 | Y-001,Y-002 | go test ./...; /healthz=200; /readyz учитывает БД |
| Y-005 | OpenAPI contract + Swagger UI и единый формат ошибок | 4 | Y-004 | спецификация валидна; swagger доступен только локально/после auth |
| Y-006 | GitHub Actions: go test/vet, lint, migrations, web build later | 3 | Y-001,Y-004 | PR blocked by failing checks; без API keys |
| Y-007 | Одноразовая установка владельца + Argon2id | 6 | Y-003,Y-004 | одна регистрация атомарно; вторая отклоняется; нет ID=1 |
| Y-008 | Сессии/cookie для web, токены Keychain iOS, access guard | 7 | Y-007 | неавторизованный 401; чужой user_id не принимается |
| Y-009 | Безопасные файлы: лимиты, тип, random paths, ACL, consent | 5 | Y-007 | проверка размера/сигнатуры; запрет path traversal; нет утечки в логах |
| Y-010 | CRUD tasks/subtasks + категории/дедлайны/версии | 7 | Y-003,Y-005,Y-008 | task lifecycle и optimistic conflict 409 протестированы |
| Y-011 | Регулярная доступность, busy blocks, preferences | 6 | Y-010 | спортивные/сон/поездки блокируют планирование |
| Y-012 | Work logs, завершение и адаптивная корректировка оценок | 6 | Y-010 | фактическое время учтено; outlier не ломает прогноз |
| Y-013 | Локальное хранение, PDF text extraction | 5 | Y-009,Y-010 | разбор текстового PDF; image-only маркируется unsupported |
| Y-014 | AI provider interface + реальный облачный адаптер | 6 | Y-005,Y-013 | реальный запрос и лимит/timeout; нет отправки без consent |
| Y-015 | Structured output validation + review/edit/approve | 7 | Y-014,Y-010 | невалидный ответ не утверждается; ручная правка сохраняется |
| Y-016 | Interval engine: timezone, recurrence, busy/rest, 5-min rule | 8 | Y-011 | нет overlap, DST и границы суток покрыты тестами |
| Y-017 | Constraint scheduler: dependencies, capacity, priority, deadlines | 10 | Y-016,Y-015 | план выполним или явный infeasible result |
| Y-018 | Plan revision, approval, replan disruption and idempotency | 8 | Y-017,Y-012 | история неизменна; подтверждение атомарно; нет дублей |
| Y-019 | React web: login/setup, today, tasks, upload+review | 10 | Y-008,Y-010,Y-015 | сквозной сценарий по HTTP; доступные сообщения ошибок |
| Y-020 | React calendar + approve/replan, caching of last plan | 7 | Y-019,Y-018 | план виден, подтверждается, последняя версия офлайн read-only |
| Y-021 | SwiftUI native auth, today/tasks/upload/review/schedule | 16 | Y-008,Y-015,Y-018 | на iPhone iOS18+ реальные API, не только mocks |
| Y-022 | EventKit write/export, per-event mapping, permission/error UI | 7 | Y-021,Y-018 | события записаны после подтверждения; без дублей |
| Y-023 | SwiftUI cache, offline read-only; LAN TLS trust setup | 6 | Y-021 | чтение кэша без сети; только защищённое соединение |
| Y-024 | API integration/security tests + critical E2E | 8 | Y-018,Y-019,Y-021 | 8 критических сценариев проходят на тестовых данных |
| Y-025 | Метрики, приватные логи, request-id, таймауты | 4 | Y-004,Y-014 | нет PII в логах; видны ошибки и latency |
| Y-026 | Локальные резервные копии БД+файлов, restore drill | 5 | Y-003,Y-013 | из копии успешно восстановлены задача+файл |
| Y-027 | CI final, device test, runbook, security gate | 6 | Y-006,Y-022,Y-024,Y-026 | сборка чистая, на iPhone сценарий, README для восстановления |

## 13. Первый пакет к исполнению (начать сейчас)

**PR-01 foundation:** Y-001, Y-002, Y-004, Y-005, Y-006 (контракт можно начать параллельно с миграциями). Сначала зафиксировать дерево монорепозитория, `.env.example`, Makefile `up/down/test`, конфиг API, Compose с volume и healthchecks, `/healthz`/`/readyz`, openapi.yaml, CI.

**PR-02 persistence:** Y-003, затем Y-007 и Y-008. В одном SQL transaction атомарно create-owner и блокировать вторичную регистрацию. Никаких тестовых ID пользователя, пароля или токенов в исходниках.

**PR-03 first vertical slice:** Y-010 (CRUD), Y-011 (availability), Y-013/014/015 (PDF+AI review), Y-016/017/018 (план), затем реальные HTTP сценарии. Для ускорения показать CLI/curl end-to-end до начала iOS UI.

**Команды для проверки первого пакета (цель):** `docker compose -f infrastructure/compose.yaml up -d --build`, `go test ./...` в `apps/api`, `curl http://localhost:8080/healthz`, `curl http://localhost:8080/readyz`. Это требования к будущей реализации, пока команды не выполнялись.

## 14. Открытые решения/риски

1. Конкретный облачный AI и его действующие ограничения бесплатного тарифа + обработка данных: проверить до интеграции.
2. Локальный HTTPS между Mac и iPhone: выбрать доверенную CA/сертификат либо защищённый туннель и проверить на устройстве.
3. EventKit permissions + политика обновления событий: определить системные разрешения и методы записи/изменения, протестировать на iOS 18.
4. Насколько «полноценный iOS» означает идентичную функциональность вебу: для v0.1 все основные сценарии, без аналитики и будущих модулей.
5. Параметры дневной нагрузки, сна и буфера: задаются в onboarding, никогда не захардкожены как личные значения.
6. Где сохранять backups и как ограничить доступ к ним; решить до ежедневного использования.
