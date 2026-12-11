# Конструктор ботов

Продавец загружает анкету, Telegram-бот проводит по ней покупателя и сохраняет ответы как заявку.

## Backend

- `backend/core` — API для продавцов: загрузка анкеты, список заявок. Данные хранятся в JSON-файлах.
- `backend/bot` — Telegram-бот: задаёт вопросы анкеты и отправляет заявку в core.

## Запуск

```bash
cd backend
cp .env.example .env   # вписать TELEGRAM_BOT_TOKEN
make run
```

Загрузить анкету: `core/scripts/upload_survey.sh core/examples/survey_v1.json`.
Скачать заявки: `core/scripts/download_orders.sh`.

Тесты: `make test`.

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
