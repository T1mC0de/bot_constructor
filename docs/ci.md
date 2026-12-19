# Проверки в GitHub Actions

GitHub Actions публикует результаты рядом с изменениями в PR и позволяет начать
с двух независимых заданий без настройки внешнего сервиса. Внешний CI имеет
смысл при появлении особых требований к исполнителям или общих конвейеров для
нескольких репозиториев. Сейчас таких требований у проекта нет.

| Задание | Окружение | Проверки |
| --- | --- | --- |
| Backend (Go) | Версия Go из `backend/go.mod` | Тесты с детектором гонок, изолированные тесты Store и кабинета с PostgreSQL, `go vet`, сборка core и bot |
| Frontend (Node.js) | Node.js 24 LTS, npm | Установка по lockfile, Vitest, TypeScript и Oxlint, сборка Vite |

Кэши привязаны к `go.sum` и `package-lock.json`. На каждом запуске выполняются
команды проверок. Тесты используют локальные данные и заглушки, поэтому запуск
не требует токена Telegram или общей базы. Проверка Store создаёт
собственный временный PostgreSQL в Docker. Логи доступны во вкладке
**Checks** соответствующего PR. В разделе **Artifacts** запуска хранятся JSON-отчёт Go
для общего запуска, отдельный JSON кабинета с PostgreSQL и JUnit-отчёт Vitest в течение семи дней. Задания пытаются загрузить отчёты
и после ошибки теста. Для Go оболочка Bash с `pipefail` сохраняет код
завершения тестов при записи через `tee`.

Из корня репозитория выполните те же проверки локально:

```bash
(cd backend && go test -count=1 -race ./... && make lint build)
./dev/postgres-store/check.sh
CABINET_REPORT="$PWD/cabinet-tests.json" ./dev/cabinet/check.sh
(cd frontend && npm ci && npm test -- --reporter=default --reporter=junit --outputFile.junit=vitest-junit.xml && npm run lint && npm run build)
python3 dev/ci/check_report.py vitest frontend/vitest-junit.xml
```

Для чтения отчётов нужен Python 3. В общем запуске Go без базы тесты кабинета
могут получить статус `skip`. Поэтому для проверки доступа и пути покупателя
откройте `cabinet-tests.json` в архиве `go-test-report`. CI требует завершения
пакета и успешного выполнения `TestCabinetOwnershipAndPersistence` и
`TestManagerAndBuyerFlow` на отдельной базе. В `vitest-report` должна быть
хотя бы одна выполненная проверка. Пустой отчёт или ошибка теста прерывают задание.

## Обязательные проверки main

Файл `.github/rulesets/main-ci.json` задаёт обязательные проверки
`Backend (Go)` и `Frontend (Node.js)` для `main`. GitHub применяет правило
после импорта в **Settings → Rules → Rulesets**. Обе проверки должны
успешно выполняться на актуальном коммите PR. Импорт и требования к
именам проверок описаны в документации GitHub.
[Правила веток](https://docs.github.com/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/creating-rulesets-for-a-repository)

Для воспроизведения отрицательного сценария используйте отдельную тестовую
ветку с намеренно падающим тестом и откройте черновой PR в `main`.
Соответствующее задание должно завершиться с ошибкой, а среди артефактов
появиться отчёт о запуске. При активном правиле слияние блокируется.
После проверки отмените изменение теста и закройте черновик.
