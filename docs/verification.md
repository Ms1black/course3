# Проверка foundation — 31.10.2026

- Go 1.24.13 установлен локально в игнорируемую `.tools/sdk`.
- `go test ./...`: PASS (config и HTTP API).
- `go vet ./...`: PASS.
- `go build ./cmd/api`: PASS, также CGO-disabled Linux build в Docker.
- Go-файлы отформатированы `gofmt`.
- Redocly CLI 1.27.2: контракт валиден; один style warning о trailing slash `/swagger/`, сохранённом согласно ТЗ.
- `docker compose config --quiet`: PASS.
- Docker Desktop запущен; `db` и `api` healthy.
- Начальная миграция: PASS. `down 1` → `up`: PASS на свежесозданной тестовой БД.
- `apps/api/tests/schema.sql`: PASS, фикстуры откатываются. Проверены составной FK владельца, ограничения оценок, интервалов и approval timestamp.
- HTTP `GET /healthz`: 200, `{"status":"ok"}`.
- HTTP `GET /readyz`: 200, `{"status":"ready"}`.
- HTTP `GET /metrics`: 200, счётчики запросов/паник.
- HTTP `GET /swagger/`: 200.
- HTTP tests проверяют запрет служебных маршрутов для удалённого адреса и невозможность обойти его через X-Forwarded-For.

Порт хоста 8080 оказался недоступен для bind; проверка проведена с `API_PORT=18080`. Секрет БД сгенерирован автоматически и хранится только в игнорируемом `infrastructure/.env`. Стек оставлен запущенным на loopback для просмотра.

Не выполнялись: `go test -race` (предусмотрен Linux CI), GitHub Actions/branch protection/private visibility, пользовательские E2E, AI-запрос, iOS/device test, restore drill. Эти проверки не считаются пройденными.

## Рефакторинг архитектуры — 01.11.2026

- Разделены `cmd/api`, `internal/app`, `internal/config`, `internal/health`,
  `internal/platform/postgres`, `internal/transport/httpapi`.
- `go test -count=1 ./...`: PASS, включая graceful shutdown активного запроса,
  принудительное закрытие по таймауту, отмену readiness и безопасный recovery.
- `go vet ./...`: PASS; `gofmt` применён к изменённым Go-файлам.
- Windows build и `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build`: PASS.
- Собранный Windows API запущен на временном loopback-порту с заведомо
  недоступной БД: `/healthz` → 200 с `status=ok`, `/readyz` → 503,
  `/swagger/`, `/openapi.yaml`, `/metrics` → 200. Тестовый процесс остановлен.
- `go test -race` локально не выполнялся: C-компилятора нет; проверка остаётся
  в Linux CI. Полный Docker/PostgreSQL-прогон после рефакторинга не выполнялся.
  Ранее Docker Engine в текущей сессии был недоступен.
- Бизнес-функции из backlog не добавлялись. Правила их реализации описаны
  в [architecture.md](architecture.md).

## Подготовка приёмки Y-001 — 01.11.2026

- Архитектурные правила закреплены в корневом `AGENTS.md`; подготовлен
  [чеклист ручной приёмки](checklist-y-001.md).
- `git check-ignore -v --no-index`: все девять проверенных путей секретов
  и локальных артефактов игнорируются. `.env.example` не игнорируется (код 1).
- Проверка индекса на секретные файлы ничего не вывела, но отслеживаемых файлов
  пока вообще нет: `git log -1` сообщает об отсутствии коммитов в `main`.
  Это не подтверждает сохранение или публикацию проекта в Git.
- GNU Make не найден в PATH; `make help` не проверен. Приватность GitHub
  и наличие принимаемых исходников на GitHub не проверены. Y-001 не закрыт.

## Приёмка Y-001–Y-006 — 01.11.2026

- Состояние изменилось после подготовки первоначального чеклиста: локальный
  коммит `4eac377` опубликован в `main`; GitHub API подтвердил `private=true`
  и совпадение SHA удалённой ветки. Предыдущий workflow:
  [41310103044](https://github.com/Ms1black/course3/actions/runs/41310103044) — success.
- Локально повторены `go test -count=1 ./...`, `go vet ./...`, build и проверка
  gofmt: PASS. Docker API пересобран; `db` и `api` healthy, `migrate` exit 0.
- `/healthz`, `/readyz`, `/swagger/`, `/openapi.yaml`, `/metrics`: HTTP 200;
  у ответов есть `X-Request-ID`.
- На отдельном проекте `y-foundation-054f388b61` проверены пустая БД → up →
  schema assertions → down 1 → up → schema assertions: PASS. Только созданные
  тестовые контейнеры, сеть и volume удалены; рабочий volume сохранён.
- `make test` отделён от `make test-race`; `migrate-down` ограничен одним шагом.
  Добавлены CI-проверки `make help` на Ubuntu/macOS и игнорирования локальных файлов.
- GitHub API подтвердил защиту `main`: обязательный `foundation`, `strict=true`,
  `enforce_admins=true`, force push и удаление запрещены.
- Обновлённый workflow прошёл на push:
  [41314456648](https://github.com/Ms1black/course3/actions/runs/41314456648),
  и на pull request:
  [41315382786](https://github.com/Ms1black/course3/actions/runs/41315382786).
  Все jobs success: `layout (ubuntu-latest)`, `layout (macos-latest)`, `api`
  (включая race), `contract`, `stack`, `foundation`.
- [PR #1](https://github.com/Ms1black/course3/pull/1) готов к рассмотрению;
  GitHub сообщил `mergeable=true`, `mergeable_state=clean` после успешных checks.
  Обязательность check подтверждена настройками защиты; намеренно неуспешный PR
  для отрицательной проверки не создавался.
- Y-001–Y-006 отмечены `DONE`; задачи начиная с Y-007 остаются в backlog.
  Порядок ручной проверки: [checklist-foundation.md](checklist-foundation.md).

## Ревью и интеграция — 03.11.2026

- `git fetch --all --prune` выполнен; обнаружены `main` (`4eac377`) и
  `foundation/y-001-y-006` (`86f6bbf`). Рассмотрены оба коммита foundation,
  исходники Go, начальная миграция, SQL-проверки, Compose и критерии backlog.
- Блокирующих замечаний к изменениям foundation нет. CI агрегирует результаты
  всех jobs через `foundation`; пароль одноразовой БД маскируется; после
  rollback/reapply проверяется readiness. Makefile ограничивает откат одним шагом.
- Исправлен пропуск в `.gitignore`: стандартные результаты `go build ./cmd/api`
  (`apps/api/api`, `apps/api/api.exe`) теперь исключены из Git.
- На macOS: `go test ./...`, `go vet ./...`, `go build ./cmd/api`,
  `make help`, `gofmt -l apps/api`, `git diff --check`: PASS.
- Индекс проверен на `.env`, ключи и локальные каталоги: найден только
  допустимый `.env.example`. Содержимое секретов не выводилось.
- GitHub API повторно подтвердил `private=true`, обязательный `foundation`,
  strict/enforce_admins и запрет force push/удаления. Все checks для `86f6bbf`
  успешны, включая Linux race, contract и stack.
- Локально Docker daemon не запущен; PostgreSQL-интеграция, Redocly и Linux
  race повторно локально не выполнялись. Их результаты взяты из GitHub CI.
- Y-007–Y-024, Y-026 не реализованы; Y-025 и Y-027 частичны. Наличие таблиц
  не означает готовность бизнес-сценариев, tenant-scoped HTTP или optimistic locking.

## Y-007–Y-009 — 04.11.2026

- Реализованы сервисы auth/documents, PostgreSQL-адаптеры, приватный файловый
  адаптер, HTTP DTO/guards и миграция 2; обновлены OpenAPI, архитектура и AGENTS.
- Локально `go test ./...`, `go vet ./...`, `go build ./cmd/api`: PASS.
  Тест PostgreSQL пропущен без `TEST_DATABASE_URL`; он не считается пройденным.
- Unit tests: пароль Argon2id, повторный setup, неверный пароль, тип сессии,
  expiry, refresh/revoke, rate limit, cookie attributes, CSRF/Origin,
  запрет подмены user_id, TLS/forwarded headers, приватность логов,
  PDF-сигнатура/размер/имя, ACL, откат файла при ошибке метаданных, consent.
- Redocly 1.27.2: PASS, прежнее style warning `/swagger/`.
- SessionKit компилируется локально, но `swift test` не выполнен до конца:
  локальный SDK не содержит XCTest. Добавлен обязательный macOS CI job.
- Новый PostgreSQL CI job создаёт отдельную схему и проверяет конкурентный
  bootstrap, реальные HTTP setup/login/me, смену/отзыв токенов, consent,
  загрузку PDF, запрет traversal/чужого владельца и ограничение размера.
- Docker локально не запущен. CI stack проверит сборку, volume и up/down/up.
  iPhone, доверенный LAN TLS и полноценный iOS UI этим пакетом не проверяются.

### Подтверждённая приёмка пакета

GitHub checks для `832bcdb` в [PR #2](https://github.com/Ms1black/course3/pull/2)
прошли и на push, и на pull_request: `api` (Linux race/vet/build/format),
`identity-integration` (реальная PostgreSQL и HTTP), `native-keychain`
(реальное сохранение, замена и удаление в macOS Keychain), `contract`, `stack`
(Docker, миграции up/down/up, readiness), обе `layout` и итоговый `foundation`.
Локальное отсутствие PostgreSQL/XCTest компенсировано этими внешними проверками.
Y-007–Y-009 отмечены DONE по их критериям приёмки; iPhone device test не заявляется.
Индекс отдельно проверен: из секретных/локальных шаблонов отслеживается только
допустимый `.env.example`; бинарники и Swift `.build` не добавлены.

## Task core Y-010 — 05.11.2026

- Добавлен tasks-модуль с PostgreSQL-адаптером, HTTP CRUD и миграцией 3.
  Версия общая для задачи/подзадач/графа; If-Match обязателен для мутаций.
  DELETE архивирует записи и сохраняет историю; документы архива скрываются.
- Локальные `go test ./...`, `go vet ./...`, `go build ./cmd/api`: PASS.
  `gofmt` и `git diff --check`: PASS. PostgreSQL-тесты локально пропущены
  без `TEST_DATABASE_URL`; новый прогон в CI ещё ожидается.
- Unit tests проверяют lifecycle, очистку дедлайна, stale version, чужого
  владельца, цикл и незавершённые предпосылки, терминальные состояния,
  удаление рёбер, границы входных данных и две конкурентные правки одной версии.
- HTTP unit tests проверяют отсутствующие/нулевые поля, null и If-Match.
  PostgreSQL/HTTP integration расширена проверками CRUD, реального 409 при гонке,
  tenant scoping задач и подзадач, сохранения work logs при архивировании.
  Сценарий identity/files теперь создаёт задачу через HTTP и проверяет
  недоступность документов после архивирования родителя.
- OpenAPI Redocly 1.27.2: PASS; только прежний style warning `/swagger/`.
  Новый контракт описывает лимиты, фильтры, parent task version и soft delete.
- Зависимости пока только внутри одной задачи. Физическая очистка/восстановление
  архива, work-log API и адаптация оценок не реализованы этим пакетом.

### Подтверждённая приёмка Y-010

Полный push workflow для `901c870` в [PR #3](https://github.com/Ms1black/course3/pull/3)
завершился успешно: `api` (race/vet/build/format), `identity-integration`
(включая TestTaskHTTPIntegration и task → PDF → archive), `stack`
(миграция 3 up/down/up), `contract`, обе `layout`, `native-keychain` и `foundation`.
Подтверждены реальная конкурентная запись с одним 409, защита чужих задач и
подзадач, отсутствие циклов и сохранение work logs после архивирования.
Y-010 отмечено DONE. Индекс проверен на секреты и локальные артефакты:
отслеживается только допустимый `.env.example`.

Y-011: unit-тест покрывает ночные сон, спорт и поездки и исключающую правую границу. TestStoredAvailability проверяет сохранение в PostgreSQL, изоляцию владельца, конфликт версий и применение сохранённых исключений.

23.11.2026: для Y-011 локально прошли go test, vet и build. В [PR #4](https://github.com/Ms1black/course3/pull/4) для 2fb371d прошли PostgreSQL-интеграция, CI race, проверка контракта и стека с откатом и повторным применением миграции.

Y-012: TestWorkForecast проверяет минимальную выборку, выброс и границы поправки. TestTaskHTTPIntegration записывает две сессии, проверяет остаток, завершение и сумму в PostgreSQL после повторной попытки со старой версией.

Y-012: локально прошли go test, vet и build. Для 058b68b в PR #5 прошли обязательные CI-проверки, включая PostgreSQL, race и OpenAPI.

Y-013: PostgreSQL/HTTP-тест загружает текстовый PDF и PDF с растровым изображением, проверяет точный текст, статус unsupported, повторное чтение, повреждённый файл, отсутствие сессии и архивную задачу.

Локально прошли Go test/vet/build. Реальная проверка Poppler с HTTP и PostgreSQL выполнена в CI для 6dedcaa, включая повторное чтение текста и статус скана. Локально pdftotext отсутствовал.

Y-014: тест адаптера использует подмену транспорта и проверяет OAuth, chat completion и отзыв согласия между ними. Интеграционный тест использует PostgreSQL и тестовый провайдер. Реальный облачный запрос ожидает ключа и разрешённого тестового примера.

Y-015: unit-тест проверяет форму JSON и границы оценок. PostgreSQL-тест проверяет запрет утверждения текстового ответа, сохранение исправлений, изоляцию владельцев, конфликты обеих версий и отсутствие дублей.

Локально прошли go test/vet/build. Для 87b2911 в PR #8 прошли обязательные проверки CI, включая PostgreSQL, race, миграции и OpenAPI. Проверка Y-015 использовала тестовый ответ провайдера.

24.11.2026, Y-016–Y-018: локально прошли go test ./..., go vet ./..., go build ./cmd/api. TestWindowsDST покрывает обе смены времени в New York, TestNightAndPartialBusyMinute — границу суток и неполную минуту. TestConstraints проверяет зависимости, цикл, неделимую работу, резерв и дефицит. TestPlannerRevisionLifecycle прошёл три раза на отдельном PostgreSQL: конкурентное утверждение, повтор ключа, устаревшая версия, diff, история и чужой владелец. В полном локальном интеграционном запуске старый тест PDF требует отсутствующий pdftotext; Linux CI устанавливает Poppler.

Y-019 и Y-020. `apps/web/e2e.mjs` проверяет production-сборку в Chromium через HTTPS с Go API и отдельной PostgreSQL. Сценарий проходит настройку владельца, вход, согласие, настройки доступности, создание задачи, загрузку PDF, обработку недоступного AI, исправление и утверждение тестового черновика, расчёт, утверждение и перепланирование. После отключения сети страница перезагружается и показывает последнюю ревизию только для чтения. Выход удаляет кэш. Черновик создаётся как тестовая запись в БД, остальные действия проходят через UI и реальные HTTP-маршруты. Локальный запуск без Poppler проверяет ошибку разбора PDF; задание `web` в CI использует API-контейнер с Poppler и требует успешного извлечения текста.

Y-021: Xcode собрал YPlanner для симулятора iPhone 17 Pro, simctl установил и запустил приложение. Из симулятора URLSession получил ожидаемый HTTP 401 на /v1/me через доверенный локальный HTTPS. Ручное создание подзадач и запись времени используют If-Match родительской задачи. Полный UI-сценарий с авторизацией и проверку на физическом iPhone предстоит выполнить.

25.11.2026. В Y-024 восемь критических сценариев проверяются на тестовых данных:

| Сценарий | Проверка |
|---|---|
| Bootstrap, web/native login, запрет чужого доступа и ротация | TestIdentityFilesIntegration |
| Загрузка PDF и разбор текстового файла/скана | TestIdentityFilesIntegration и браузерный тест |
| Согласие, исправление AI-черновика, утверждение с конфликтом версий | TestAIAnalysisStorage с тестовым провайдером |
| Работа над подзадачей, остаток, сохранение истории | TestTaskHTTPIntegration |
| Доступность и невыполнимый план | TestStoredAvailability и TestConstraints |
| Подтверждение плана и перепланирование с сохранением истории | TestPlannerRevisionLifecycle и apps/web/e2e.mjs |
| Экспорт, повтор после записи без идентификатора и удаление | TestPlannerRevisionLifecycle и apps/ios/tests/simulator.sh |
| Офлайн-чтение последней ревизии и очистка кэша | apps/web/e2e.mjs и apps/ios/tests/simulator.sh |

Локально прошли go test, vet и build, PostgreSQL-проверки календаря, задач, AI и доступности, сборка SwiftUI и тест на симуляторе с отдельным bundle ID. EventKit создал одно событие при двух записях, затем удалил его. Кэш восстановил утверждённую ревизию и очистился. TestErrorAndDurationMetrics проверяет 4xx/5xx и агрегированную длительность; TestRecoveryDoesNotExposeSecrets проверяет приватность. Restore drill поднял изолированный PostgreSQL, восстановил задачу с PDF в другую базу и сравнил байты с оригиналом. Отложены живой GigaChat, подписанная сборка на физическом iPhone, доверие LAN TLS на нём и полный сквозной прогон.

25.11.2026: для Y-021 симулятор проверил маршрут и UTC-поля предложения при новой занятости, а также отдельный маршрут обычного расчёта. Приложение собрано, установлено и запущено. Нажатия по всему сценарию на физическом устройстве остаются частью финальной проверки.

25.11.2026, проверка безопасности. Restore drill проверяет отсутствие сессий и старых разрешений AI как в новых дампах, так и при восстановлении старой копии с действующими записями. Задача и PDF сохраняются. Браузерный прогон на отдельном порту проверяет, что выход в одной вкладке закрывает план и в другой. При сетевой ошибке онлайн браузер не открывает сохранённые данные как офлайн-план. Vite обновлён с 7.0.0 до 7.3.8; после обновления npm audit сообщил 0 известных уязвимостей в npm-графе. Секретные .env, ключи и сертификаты по проверенным шаблонам в индексе Git отсутствуют.

TestPetRewards на PostgreSQL проверяет начисление для трёх завершённых подзадач, повторное открытие и завершение, порог одежды, конфликт версии кормления и чтение другого владельца. Прошли Go test/vet/build. SwiftUI с вкладкой питомца и графическим календарём собран и запущен в симуляторе.
