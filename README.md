# Конструктор ботов

Продавец загружает анкету, Telegram-бот проводит по ней покупателя и сохраняет ответы как заявку.

## Backend

- `backend/core` — API для продавцов: загрузка анкеты, список заявок. Данные хранятся в PostgreSQL.
- `backend/bot` — Telegram-бот: задаёт вопросы анкеты и отправляет заявку в core.

## Запуск через Docker Compose

Нужны Docker и Docker Compose v2. Скопируйте пример и укажите в корневом
`.env` локальный пароль PostgreSQL. Его можно получить командой
`openssl rand -hex 24`.

```bash
cp .env.compose.example .env
# Заполните POSTGRES_PASSWORD в .env
docker compose up --build --wait
```

Кабинет доступен на [localhost:8080](http://127.0.0.1:8080). Проверка готовности
находится по адресу [localhost:8080/healthz](http://127.0.0.1:8080/healthz).
Если порт занят, задайте `WEB_PORT` в корневом `.env`. PostgreSQL и core доступны
внутри сети Compose, а Nginx отдаёт сборку фронтенда и направляет `/api/`
в core. Compose применяет миграции после готовности базы.

Чтобы запустить и Telegram-бота, добавьте `TELEGRAM_BOT_TOKEN` в корневой
`.env` и выполните `docker compose --profile telegram up --build --wait`.
Обычный запуск позволяет пользоваться кабинетом без токена.

`docker compose down` останавливает сервисы, сохраняя данные в томе PostgreSQL.
Для проверки запуска, записи анкеты и заявки и их сохранности после
перезапуска выполните `./dev/compose/check.sh`. Этот сценарий использует
собственный Compose-проект, случайный локальный порт и отдельный том, который
удаляет при завершении.

## Запуск без Docker Compose

Создайте базу PostgreSQL, задайте `DATABASE_URL` и примените миграции из корня
репозитория установленной командой [golang-migrate](https://github.com/golang-migrate/migrate).
Core требует применённую схему.

```bash
migrate -path backend/core/migrations -database "$DATABASE_URL" up
```

```bash
cd backend
cp .env.example .env   # вписать DATABASE_URL и TELEGRAM_BOT_TOKEN
make run
```

Загрузить анкету: `core/scripts/upload_survey.sh core/examples/survey_v1.json`.
Скачать заявки: `core/scripts/download_orders.sh`.

Тесты: `make test`. Проверка PostgreSQL запускается из корня командой
`./dev/postgres-store/check.sh` и использует временный Docker-контейнер.

### Перенос старых JSON-файлов

Остановите старый core, сохраните копию исходных JSON-файлов и примените
миграции к пустой базе. Из `backend` выполните:

```bash
make import-json SURVEY_FILE=data/survey.json ORDERS_FILE=data/orders.json
```

Для пробного прогона на отдельной пустой базе используйте
`make import-json SURVEY_FILE=core/examples/survey_v1.json ORDERS_FILE=core/examples/orders_v1.json`.
Импорт сохраняет ID, время, тексты ответов и их порядок. PostgreSQL назначает
новые ID после максимального перенесённого ID. Импорт выполняется одной
транзакцией и отказывается менять непустую базу. Исходные файлы используются
только для чтения.

Начальная схема хранит одну текущую анкету и снимки формулировок в ответах.
Владельцы и версии появятся отдельной миграцией. Пока core следует запускать
на loopback, как задано в примере конфигурации.

## Проверки из чистого checkout

Установите GNU Make, Go 1.22 или новее, Node.js 24 LTS с npm и компилятор C
для детектора гонок Go. На macOS подойдут Xcode Command Line Tools, на Linux —
GCC или Clang. Из корня репозитория запустите:

```bash
make check
```

Команда печатает версии Go, Node.js и npm. Backend запускает существующие
тесты с детектором гонок, `go vet` и сборку core и бота. Frontend устанавливает
зависимости по lockfile через `npm ci`, запускает тесты и линт и собирает Vite.
Сборки появляются в `backend/bin/` и `frontend/dist/`.

Для проверки одной части доступны `make check-backend` и `make check-frontend`.
Первый запуск с пустыми кэшами требует доступа к реестрам зависимостей.
Проверки обходятся без `.env`, токена Telegram и работающих сервисов.

Тесты HTTP-клиента открывают временный порт на loopback. В ограниченной
среде потребуется разрешение на локальный порт. Если Go 1.22 на macOS
завершает тесты с ошибкой `dyld: missing LC_UUID load command`, используйте
системный компоновщик:

```bash
GOFLAGS='-ldflags=-linkmode=external' make check
```

## API кабинета v2

[Контракты OpenAPI](backend/openapi/seller-v2.json) и
[настройка backend, SMTP и Telegram manager](backend/README.md).
Авторизация, серверные боты владельца, анкеты, подключение через менеджера,
заявки со статусами и статистика доступны через /api/v2.
