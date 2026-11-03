# Приёмка Y-001–Y-006

## Что реализовано

- Y-001: монорепозиторий, README, `.gitignore`, Makefile и архитектурные правила.
- Y-002: PostgreSQL и API в Docker Compose, healthchecks, постоянный volume.
- Y-003: начальная схема, SQL up/down, составные внешние ключи с `user_id`.
- Y-004: Go API, конфигурация, liveness/readiness, graceful shutdown.
- Y-005: OpenAPI, локальный Swagger, единый формат ошибок с request ID.
- Y-006: CI для Go, контракта, стека и миграций; обязательный check `foundation`.

## Проверка локально

Из корня проекта, при запущенном Docker Desktop с Linux containers:

```powershell
make help
docker compose -f infrastructure/compose.yaml up -d --build --wait api
docker compose -f infrastructure/compose.yaml ps -a
```

- [ ] `make help` выводит команды и завершается с кодом 0.
- [ ] `db` и `api` имеют статус `healthy`; `migrate` завершился с кодом 0.
- [ ] Открой http://localhost:18080/healthz — `{"status":"ok"}`.
- [ ] Открой http://localhost:18080/readyz — `{"status":"ready"}`.
- [ ] Открой http://localhost:18080/swagger/ — видны служебные маршруты.
- [ ] Открой http://localhost:18080/openapi.yaml — возвращается спецификация.
- [ ] Открой http://localhost:18080/metrics — есть счётчики `requests` и `panics`.

Порт 18080 соответствует текущему `API_PORT` в `infrastructure/.env`.
При другом значении используй его. Для Swagger нужен интернет для загрузки UI.

Дополнительная проверка зависимости readiness от БД (временно отключает БД):

```powershell
docker compose -f infrastructure/compose.yaml stop db
curl.exe -i http://localhost:18080/healthz
curl.exe -i http://localhost:18080/readyz
docker compose -f infrastructure/compose.yaml start db
```

- [ ] Пока БД остановлена, `/healthz` возвращает 200, `/readyz` — 503
  с безопасной ошибкой `DATABASE_UNAVAILABLE` и `request_id`.
- [ ] После запуска БД `/readyz` снова возвращает 200.

Для остановки стека с сохранением данных: `docker compose -f infrastructure/compose.yaml down`.
Откат миграций и `down -v` удаляют данные; в приёмке они выполняются только
на отдельной одноразовой БД, а не на рабочем volume.

## Проверка GitHub

- [ ] У [репозитория](https://github.com/Ms1black/course3) стоит отметка **Private**.
- [ ] В [Actions](https://github.com/Ms1black/course3/actions) зелёный workflow `checks`:
  `layout` на Ubuntu/macOS, `api`, `contract`, `stack`, итоговый `foundation`.
- [ ] Для `main` требуется успешный `foundation`, включена актуальность ветки
  и применение правил к администратору; force push и удаление запрещены.
- [ ] PR с незавершённым/неуспешным обязательным check нельзя слить.

`api` выполняет форматирование, vet, race tests и сборку. `stack` проверяет
свежие миграции, tenant FK и ограничения, down/up, повторную готовность API.
В CI используется случайный пароль одноразовой БД; AI/API-ключи не нужны.
`layout` проверяет `make help` и исключение локальных файлов из Git.

`make test` запускает обычные Go-тесты; `make test-race` требует C-компилятор,
поэтому race-проверка гарантированно выполняется в Linux CI.

Доказательства выполненных проверок и ограничения: [verification.md](verification.md).
Пользовательские задачи, авторизация, AI и интерфейсы начинаются с Y-007.
