# Event Booking Service

Backend-сервис бронирования мест на мероприятия на Go.

Приложение позволяет создавать мероприятия и пользователей, бронировать места, подтверждать бронирования и автоматически отменять неподтверждённые брони после истечения установленного времени.

Для хранения данных используется **PostgreSQL**. При создании бронирования применяется транзакционная блокировка мероприятия, чтобы предотвратить превышение доступного количества мест при конкурентных запросах.

## Возможности

* создание мероприятий;
* получение списка мероприятий;
* получение подробной информации о мероприятии;
* создание пользователей;
* получение списка пользователей;
* бронирование мест;
* защита от повторного бронирования;
* контроль количества доступных мест;
* подтверждение бронирования;
* поддержка платных и бесплатных мероприятий;
* TTL для неподтверждённых бронирований;
* автоматическая отмена просроченных броней;
* фоновый scheduler;
* PostgreSQL transactions;
* row-level locking;
* retry при обращении к базе данных;
* migrations;
* graceful shutdown;
* Docker;
* Docker Compose;
* простой web-интерфейс;
* автоматизация через Makefile.

## Архитектура

```text
HTTP API
   │
   ▼
 Handler
   │
   ▼
 Service
   │
   ▼
Repository
   │
   ▼
PostgreSQL

Scheduler
   │
   └──► Booking Service
            │
            ▼
        PostgreSQL
```

Проект разделён на несколько независимых уровней.

### Handler

HTTP-слой отвечает за:

* обработку запросов;
* JSON;
* URL parameters;
* HTTP status codes;
* преобразование входных данных в domain-модели.

### Service

Содержит бизнес-логику:

* создание мероприятий;
* создание пользователей;
* бронирование;
* выбор начального статуса брони;
* подтверждение бронирования;
* получение информации о мероприятиях;
* получение бронирований пользователя.

### Repository

Отвечает за PostgreSQL:

* CRUD-операции;
* транзакции;
* блокировки;
* подсчёт занятых мест;
* изменение статусов;
* получение активных бронирований.

### Scheduler

Фоновый процесс периодически ищет просроченные неподтверждённые бронирования и переводит их в состояние `cancelled`.

Интервал задаётся конфигурацией:

```text
SCHEDULER_INTERVAL
```

В Docker Compose по умолчанию:

```text
15s
```

## Модель мероприятия

Мероприятие содержит:

```text
id
title
description
event_date
total_spots
requires_payment
booking_ttl
created_at
updated_at
```

### `total_spots`

Определяет максимальное количество одновременно активных бронирований.

### `requires_payment`

Определяет необходимость подтверждения бронирования.

Если:

```text
requires_payment = false
```

бронирование сразу создаётся со статусом:

```text
confirmed
```

Если:

```text
requires_payment = true
```

оно создаётся как:

```text
pending
```

и должно быть подтверждено до истечения `booking_ttl`.

## Статусы бронирования

В проекте используются три состояния:

```text
pending
confirmed
cancelled
```

### Pending

Бронь создана, но ещё не подтверждена.

### Confirmed

Бронирование успешно подтверждено.

### Cancelled

Неподтверждённая бронь была автоматически отменена после истечения TTL.

Активными считаются:

```text
pending
confirmed
```

Именно они учитываются при подсчёте занятых мест.

## Жизненный цикл бронирования

Для мероприятия с подтверждением:

```text
             подтверждение
pending ───────────────────► confirmed
   │
   │ TTL истёк
   ▼
cancelled
```

Для мероприятия без необходимости подтверждения:

```text
booking ──► confirmed
```

## Защита от превышения количества мест

При создании бронирования используется PostgreSQL-транзакция.

Сначала строка мероприятия блокируется:

```sql
SELECT total_spots
FROM events
WHERE id = $1
FOR UPDATE
```

Затем внутри той же транзакции подсчитываются активные бронирования.

Если:

```text
active_bookings >= total_spots
```

новая бронь не создаётся.

Такой подход предотвращает ситуацию, когда несколько параллельных запросов одновременно видят последнее свободное место и создают несколько бронирований.

## Защита от повторного бронирования

Пользователь не может иметь несколько активных броней на одно и то же мероприятие.

При нарушении ограничения сервис возвращает ошибку:

```text
already booked
```

## TTL бронирования

Каждое мероприятие может иметь собственное время подтверждения:

```text
booking_ttl
```

Через API значение передаётся в минутах:

```json
{
  "booking_ttl_min": 15
}
```

Если бронь не была подтверждена за это время, scheduler автоматически переводит её из:

```text
pending
```

в:

```text
cancelled
```

Освободившееся место снова становится доступным.

## REST API

### Мероприятия

| Метод  | Endpoint                  | Назначение                  |
| ------ | ------------------------- | --------------------------- |
| `POST` | `/api/events`             | создать мероприятие         |
| `GET`  | `/api/events`             | получить список мероприятий |
| `GET`  | `/api/events/:id`         | подробная информация        |
| `POST` | `/api/events/:id/book`    | забронировать место         |
| `POST` | `/api/events/:id/confirm` | подтвердить бронь           |

### Пользователи

| Метод  | Endpoint                  | Назначение                |
| ------ | ------------------------- | ------------------------- |
| `POST` | `/api/users`              | создать пользователя      |
| `GET`  | `/api/users`              | получить пользователей    |
| `GET`  | `/api/users/:id/bookings` | бронирования пользователя |

### Служебные endpoints

| Метод | Endpoint  | Назначение                     |
| ----- | --------- | ------------------------------ |
| `GET` | `/health` | health check                   |
| `GET` | `/`       | пользовательский web-интерфейс |
| `GET` | `/admin`  | административный web-интерфейс |

## Создание пользователя

```http
POST /api/users
Content-Type: application/json
```

Пример:

```json
{
  "username": "semyon"
}
```

Сервис автоматически создаёт UUID пользователя.

## Создание мероприятия

```http
POST /api/events
Content-Type: application/json
```

Пример:

```json
{
  "title": "Go Conference",
  "description": "Конференция для Go-разработчиков",
  "event_date": "2026-10-10T15:00:00Z",
  "total_spots": 100,
  "requires_payment": true,
  "booking_ttl_min": 15
}
```

## Получение списка мероприятий

```http
GET /api/events
```

Мероприятия возвращаются в порядке даты проведения.

## Информация о мероприятии

```http
GET /api/events/<event_id>
```

Кроме основной информации возвращается:

```text
available_spots
bookings
```

`available_spots` вычисляется с учётом активных бронирований.

## Бронирование

```http
POST /api/events/<event_id>/book
Content-Type: application/json
```

```json
{
  "user_id": "<user_uuid>"
}
```

Возможные ситуации:

* мероприятие не найдено;
* пользователь не найден;
* свободных мест нет;
* пользователь уже забронировал мероприятие;
* бронирование успешно создано.

## Подтверждение бронирования

```http
POST /api/events/<event_id>/confirm
Content-Type: application/json
```

```json
{
  "user_id": "<user_uuid>"
}
```

Подтвердить можно только бронь со статусом:

```text
pending
```

и только до истечения TTL.

После подтверждения:

```text
pending → confirmed
```

## Бронирования пользователя

```http
GET /api/users/<user_id>/bookings
```

Возвращает историю бронирований пользователя в порядке от новых к старым.

## Retry при работе с PostgreSQL

Repository использует retry strategy:

```text
Attempts: 3
Delay:    500 ms
Backoff:  2
```

Это позволяет повторять часть операций при временных ошибках обращения к базе данных.

## Graceful Shutdown

Приложение обрабатывает:

```text
SIGINT
SIGTERM
```

После получения сигнала:

1. отменяется общий `context`;
2. останавливается scheduler;
3. HTTP-сервер прекращает принимать новые запросы;
4. вызывается `Shutdown`;
5. закрывается подключение к PostgreSQL.

## Миграции

Миграции выполняются через **Goose**.

При старте приложения вызывается:

```text
goose.Up(...)
```

и применяются migrations из директории:

```text
migrations/
```

## Структура проекта

```text
.
├── cmd
│   └── event-booking
│       └── main.go
│
├── config
│
├── internal
│   ├── app
│   ├── config
│   ├── domain
│   ├── handler
│   ├── repository
│   ├── router
│   ├── scheduler
│   └── service
│
├── migrations
├── web
├── Dockerfile
├── docker-compose.yml
├── makefile
├── go.mod
└── go.sum
```

## Запуск

### Клонирование

```bash
git clone https://github.com/MarmulevSemyon/event-booking-service.git
cd event-booking-service
```

## Запуск через Docker Compose

Рекомендуемый способ:

```bash
make docker-up
```

Перед запуском Docker Compose Makefile выполняет проверки:

```text
fmt → vet → lint
```

После этого:

```bash
docker compose up --build -d
```

Запускаются:

* PostgreSQL;
* Event Booking Service.

PostgreSQL имеет health check, а приложение запускается после готовности базы.

Сервис доступен:

```text
http://localhost:8080
```

Health check:

```text
http://localhost:8080/health
```

PostgreSQL также доступен с host-машины на:

```text
localhost:5433
```

## Просмотр логов

```bash
make docker-logs
```

## Остановка

```bash
make docker-down
```

## Полный перезапуск

```bash
make docker-restart
```

Команда выполняет:

```bash
docker compose down -v
docker compose up --build -d
```

> `docker-restart` удаляет PostgreSQL volume, поэтому данные базы будут потеряны.

## Локальный запуск

```bash
make run
```

Команда выполняет:

```bash
go run ./cmd/event-booking
```

Для локального запуска PostgreSQL должен быть доступен согласно конфигурации приложения.

## Сборка

```bash
make build
```

Перед сборкой выполняется:

```text
fmt → vet → lint → build
```

Бинарный файл:

```text
bin/event-booking
```

## Проверка качества кода

### Форматирование

```bash
make fmt
```

### Go Vet

```bash
make vet
```

`vet` автоматически зависит от `fmt`.

### Линтер

```bash
make lint
```

Цепочка:

```text
fmt
 ↓
vet
 ↓
golint
```

Если `golint` отсутствует:

```bash
go install golang.org/x/lint/golint@latest
```

## Основные команды Makefile

| Команда               | Назначение                                |
| --------------------- | ----------------------------------------- |
| `make run`            | локальный запуск                          |
| `make build`          | проверки и сборка приложения              |
| `make fmt`            | форматирование Go-кода                    |
| `make vet`            | форматирование + `go vet`                 |
| `make lint`           | форматирование + `go vet` + `golint`      |
| `make docker-up`      | проверки + запуск Docker Compose          |
| `make docker-down`    | остановка Docker Compose                  |
| `make docker-logs`    | просмотр логов                            |
| `make docker-restart` | пересоздание окружения с удалением volume |
| `make clean`          | удаление собранных бинарных файлов        |

## Очистка

```bash
make clean
```

Удаляет:

```text
bin/
```

## Использованные технологии

* **Go**
* **PostgreSQL**
* **REST API**
* **HTTP**
* **JSON**
* **SQL**
* **Database Transactions**
* **Row-Level Locking**
* **Background Scheduler**
* **Context**
* **Graceful Shutdown**
* **Goose migrations**
* **Docker**
* **Docker Compose**
* **Makefile**
* **WB Framework**

## Демонстрируемые навыки

### Backend-разработка на Go

Построение backend-сервиса с разделением приложения на:

```text
domain
repository
service
handler
router
scheduler
```

### REST API

Разработка HTTP API для пользователей, мероприятий и бронирований.

### PostgreSQL

Работа с:

* SQL;
* connection pool;
* транзакциями;
* агрегатными запросами;
* ограничениями целостности;
* migrations.

### Работа с конкурентными запросами

При бронировании используется:

```sql
SELECT ... FOR UPDATE
```

для сериализации конкурентных изменений одного мероприятия.

Это предотвращает overbooking при одновременной попытке нескольких пользователей занять последние доступные места.

### Database Transactions

Проверка количества мест и создание бронирования выполняются в рамках одной транзакции.

### Business Logic

Реализован жизненный цикл бронирования:

```text
pending → confirmed
   │
   └──→ cancelled
```

с различным поведением для платных и бесплатных мероприятий.

### Background Jobs

Реализован scheduler на основе:

* goroutine;
* `time.Ticker`;
* `context.Context`.

Он периодически очищает просроченные неподтверждённые бронирования.

### Context и Cancellation

Scheduler и HTTP-сервер используют общий жизненный цикл приложения и корректно реагируют на завершение процесса.

### Graceful Shutdown

Обработка `SIGINT` и `SIGTERM`, корректная остановка HTTP-сервера, scheduler и подключений к базе данных.

### Repository Pattern

Работа с PostgreSQL изолирована в repository layer, а service layer зависит от интерфейсов.

### Dependency Injection

Repository передаются в service, а service — в HTTP handlers через конструкторы.

### Retry

Использование retry strategy для операций с PostgreSQL при временных ошибках.

### UUID

Генерация уникальных идентификаторов пользователей, мероприятий и бронирований.

### Docker и Docker Compose

Контейнеризация приложения и PostgreSQL и настройка health checks.

### Makefile

Автоматизация:

* форматирования;
* статического анализа;
* линтинга;
* сборки;
* локального запуска;
* управления Docker Compose.

## История проекта

Проект разработан в рамках программы подготовки Go-разработчиков **WB Tech**.

Основная цель проекта — практическая работа с конкурентным бронированием ресурсов, PostgreSQL-транзакциями, блокировками, фоновыми задачами, REST API и слоистой архитектурой Go-приложения.
