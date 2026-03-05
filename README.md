# Task Management Service (Team Collaboration)

REST API сервис для управления задачами внутри команд с ролевой моделью, аудитом изменений и аналитическими SQL-запросами.

## Что реализовано

- Регистрация и аутентификация пользователей (JWT)
- Команды и роли (`owner`, `admin`, `member`)
- Задачи с фильтрацией и пагинацией
- История изменений задач (аудит)
- Комментарии к задачам
- Аналитические endpoint'ы со сложными SQL
- Кеш списка задач в Redis (TTL 5 минут)
- Rate limiting (100 запросов/мин на пользователя)
- Circuit breaker для отправки инвайтов (mock email service)
- Graceful shutdown
- Prometheus метрики
- Конфигурация через YAML + ENV override

## Технологии

- Go 1.25+
- MySQL 8.4
- Redis 7.4
- Docker / Docker Compose
- testcontainers-go (интеграционные тесты)

## Структура данных

Таблицы:

- `users`
- `teams`
- `team_members` (many-to-many + role)
- `tasks`
- `task_history`
- `task_comments`

Ключевые связи:

- `teams.created_by -> users.id`
- `team_members.user_id -> users.id`
- `team_members.team_id -> teams.id`
- `tasks.assignee_id -> users.id`
- `tasks.team_id -> teams.id`
- `tasks.created_by -> users.id`
- `task_history.task_id -> tasks.id`
- `task_history.changed_by -> users.id`
- `task_comments.task_id -> tasks.id`
- `task_comments.user_id -> users.id`

## Быстрый запуск

1. Убедиться, что свободен порт `8080` (или изменить порт в `docker-compose.yml`).
2. Запустить сервис:

```bash
docker compose up -d --build
```

3. Проверить статус:

```bash
curl http://localhost:8080/healthz
```

Ожидаемый ответ:

```json
{"status":"ok"}
```

4. Остановить:

```bash
docker compose down -v
```

## Основные endpoint'ы

### Auth

- `POST /api/v1/register`
- `POST /api/v1/login`

### Teams

- `POST /api/v1/teams`
- `GET /api/v1/teams`
- `POST /api/v1/teams/{id}/invite`

### Tasks

- `POST /api/v1/tasks`
- `GET /api/v1/tasks?team_id=1&status=todo&assignee_id=5&page=1&limit=20`
- `PUT /api/v1/tasks/{id}`
- `GET /api/v1/tasks/{id}/history`
- `POST /api/v1/tasks/{id}/comments`
- `GET /api/v1/tasks/{id}/comments`

### Analytics

- `GET /api/v1/analytics/team-stats`
- `GET /api/v1/analytics/top-creators`
- `GET /api/v1/analytics/integrity/issues`

### Service

- `GET /healthz`
- `GET /metrics`

## Сложные SQL-запросы

1. Для каждой команды: название, количество участников, количество `done` задач за последние 7 дней.
2. Топ-3 пользователя по количеству созданных задач в каждой команде за месяц (оконная функция).
3. Поиск задач, где `assignee` не является членом команды задачи.

## Нефункциональные требования

- Индексы в MySQL добавлены (включая отдельную миграцию `002_performance_indexes.sql`)
- Пул соединений к БД настроен (`max_open_conns`, `max_idle_conns`, `conn_max_lifetime`)
- Пагинация на уровне SQL (`LIMIT/OFFSET`)
- Redis-кеш списка задач команды + инвалидация при изменениях
- Метрики запросов/ошибок/латентности в Prometheus

## Конфигурация

Базовый файл: `config/config.yaml`

Поддерживаемые ENV override (ключевые):

- `APP_PORT`
- `MYSQL_DSN`
- `REDIS_ADDR`, `REDIS_PASSWORD`, `REDIS_DB`
- `JWT_SECRET`, `JWT_TTL`
- `RATE_LIMIT_RPM`
- `REDIS_TTL_SECONDS`
- `EMAIL_FAILURE_RATE`
- `CONFIG_PATH`

## Тестирование

Unit тесты:

```bash
go test ./...
```

Покрытие критичной бизнес-логики:

```bash
go test ./internal/service -coverprofile=coverage_service
go tool cover -func=coverage_service
```

Интеграционные тесты с MySQL (testcontainers):

```bash
go test -tags=integration ./internal/repository/mysql -v
```
