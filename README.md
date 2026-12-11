# Конструктор ботов

Продавец загружает анкету, Telegram-бот проводит по ней покупателя и сохраняет ответы как заявку.

## Backend

- `backend/core` — API для продавцов: загрузка анкеты, список заявок. Данные хранятся в PostgreSQL.
- `backend/bot` — Telegram-бот: задаёт вопросы анкеты и отправляет заявку в core.

## Запуск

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
