# Демонстрация на localhost

Нужны Docker Desktop, openssl и доступ в интернет для Docker-образов и настоящего
Telegram. Собственный домен и HTTPS не требуются. Запускайте скрипт из актуальной версии проекта.

Из корня проекта:

```sh
./dev/local/start.sh
```

Команда создаёт .env.local с локальным паролем базы, ключом шифрования и секретом,
поднимает PostgreSQL с миграциями, core, фронтенд, Swagger и почту Mailpit.
Повторный запуск сохраняет ключи и данные.

- Фронтенд — http://localhost:8080
- API — http://localhost:8081
- Почтовый ящик — http://localhost:8025
- Swagger UI — http://localhost:8082

Mailpit принимает письма от core и показывает их в браузере. Доставка во внешний
почтовый ящик не выполняется. Можно использовать owner@example.test.
SMTP — протокол отправки писем. Здесь SMTP-сервер уже включён в Compose,
реквизиты почтового провайдера не нужны.

## Вход

POST http://localhost:8081/api/v2/auth/challenges
с JSON {"email":"owner@example.test"} возвращает challenge_id.
Откройте Mailpit, прочитайте шестизначный код.
POST /api/v2/auth/sessions с {"challenge_id":"...","code":"..."}
возвращает access_token. В Postman установите Bearer Token для следующих запросов.

## Реальный Telegram

1. Создайте своего менеджера в BotFather и включите Bot Management Mode
   в настройках его Mini App. Это один менеджер для сервиса.
2. Запишите в .env.local токен менеджера и его username без @.
3. Повторите ./dev/local/start.sh.
4. POST /api/v2/me/telegram-link. Откройте возвращённый URL в Telegram и нажмите
   Start. GET /api/v2/me должен вернуть ненулевой telegram_id.
5. POST /api/v2/bots с {"name":"Цветы","template_id":"orders"}.
   Сохраните id как botId. При желании измените вопросы PUT /bots/{botId}/survey
   с заголовком If-Match, равным revision из GET бота.
6. POST /api/v2/bots/{botId}/connection с {"username":"your_unique_demo_bot"}.
   Откройте URL тем Telegram-аккаунтом, который подтвердили в шаге 4,
   и подтвердите создание бота.
7. GET /api/v2/bots/{botId}/connection должен показать connected.
8. POST /api/v2/bots/{botId}/publish, затем GET /api/v2/bots/{botId}/share.
9. Откройте ссылку на нового бота, нажмите Start, ответьте на все вопросы.
10. GET /api/v2/bots/{botId}/orders покажет заявку.
    PATCH /api/v2/bots/{botId}/orders/{orderId}/status с {"status":"done"}
    меняет её статус. GET /api/v2/bots/{botId}/statistics?days=7 показывает воронку.

Все запросы после входа отправляются с Authorization: Bearer ACCESS_TOKEN.
Операции и JSON-схемы описаны в backend/openapi/seller-v2.json.

Core получает события через исходящие getUpdates для менеджера и каждого
подключённого бота. HTTPS-webhook в локальном режиме отключается с сохранением
очереди. Не запускайте одновременно другой polling-процесс с теми же токенами.
Этот режим рассчитан на один экземпляр core. После рестарта он находит
подключённых ботов в БД и возобновляет получение событий.
Примерно через две секунды после подключения запускается получение событий
нового бота. Внешние webhook-маршруты сохраняют проверку секрета.

Остановить локальную демонстрацию с сохранением данных:

```sh
docker compose --env-file .env.local -f compose.local.yaml down
```

Для просмотра ошибок:

```sh
docker compose --env-file .env.local -f compose.local.yaml logs --tail=100 core
```

Тесты подменяют только Telegram HTTP. Живой сценарий требует вашего менеджера
и подтверждений в Telegram. Фронтенд подключён к API v2. Путь можно пройти через браузер и Telegram,
а отдельные операции проверить через Swagger или Postman.

## Работа через Swagger UI

Откройте http://localhost:8082. Разделы соответствуют группам OpenAPI,
поиск фильтрует операции. Для запроса раскройте операцию, нажмите Try it out,
заполните поля и нажмите Execute. Ответ и HTTP-код появятся ниже.

1. В Auth выполните Request code с email owner@example.test.
2. Прочитайте код в Mailpit http://localhost:8025.
3. В Auth выполните Verify code с полученным challenge_id и кодом.
4. Скопируйте access_token. Нажмите Authorize сверху и вставьте только токен,
   без префикса Bearer. Нажмите Authorize и закройте окно.
5. Проверьте Get profile в Account. Далее можно создавать ботов, сохранять
   вопросы, подключать Telegram, менять статусы заявок и смотреть статистику.
6. Swagger не подставляет bot_id и revision из предыдущих ответов автоматически.
   Скопируйте id бота в path-параметр, revision — в If-Match при сохранении анкеты.
7. После Logout нажмите Authorize → Logout, чтобы убрать токен из текущего UI.

Swagger загружает существующий backend/openapi/seller-v2.json.
API-запросы идут через nginx этого же localhost:8082 к core. CORS-настройки
не требуются. Ключи и код входа вводятся локально, внешний validator отключён.
Авторизация сохраняется в памяти текущей страницы и сбрасывается при обновлении.
Кнопка Execute выполняет настоящие действия, включая удаление и публикацию.

При занятом порте задайте LOCAL_SWAGGER_PORT в .env.local и повторите start.sh.

Уведомления о новых заявках включаются отдельно в «Настройках» каждого бота после подтверждения Telegram владельца. Они приходят от менеджера и работают с локальным polling. На localhost уведомление содержит ответы без кнопки перехода: локальный кабинет недоступен с телефона. Для публичного запуска задайте `CABINET_URL=https://адрес-кабинета` в окружении core; тогда появится кнопка «Открыть заявку». Не блокируйте менеджера после подтверждения аккаунта.
