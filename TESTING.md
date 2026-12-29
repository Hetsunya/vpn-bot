# Тестирование

Быстрые тесты не требуют PostgreSQL, Telegram, Crypto Pay или 3x-ui:

```powershell
gofmt -l (Get-ChildItem -Recurse -Filter *.go | ForEach-Object FullName)
go vet ./...
go test ./...
go test -race ./...
```

## PostgreSQL integration tests

Запустите изолированную БД, затем передайте DSN только тесту:

```powershell
docker compose -p vpn-bot-tests -f docker-compose.test.yml up -d --wait
$env:TEST_POSTGRES_DSN = 'postgres://vpn_test:vpn_test@localhost:54329/vpn_test?sslmode=disable'
go test -count=1 -tags=integration ./internal/migrate ./internal/repository ./internal/service
Remove-Item Env:TEST_POSTGRES_DSN
docker compose -p vpn-bot-tests -f docker-compose.test.yml down
```

Тест создаёт отдельную PostgreSQL schema на каждый сценарий, применяет
миграции, а затем удаляет schema. Он отдельно проверяет чистую БД и upgrade с
миграций `00001`–`00002`. Пакет `internal/migrate` также проверяет повторный
запуск, одновременные старты, контрольные суммы, откат при ошибке и принятие
старых схем версий 1–5. Без `TEST_POSTGRES_DSN` интеграционные тесты пропускаются.

Пакет `internal/service` проверяет одновременное создание и подтверждение
счёта, повторную доставку, продление через другой способ оплаты и повторную
настройку сервера. Для ручной проверки оплаты без вебхука используйте
[инструкцию для тестовой сети](README.md#local-checkout-test-without-a-public-webhook).

Семантика состояний: `payments.status=active` означает созданный, но ещё не
применённый invoice; `applied` означает, что право доступа уже зафиксировано
в транзакции. Статус синхронизации панели хранится отдельно в
`payment_applications.sync_status` (`pending`, `retry`, `synced`).

Тесты `internal/client/panel` используют только `httptest.Server`: они проверяют
точные HTTP-запросы клиента, но не являются доказательством совместимости с
установленной 3x-ui или работоспособности Xray-туннеля.

## Ручная проверка настоящей панели

Пока нет безопасного opt-in набора реальных integration-тестов (`NODE-02`), не
запускайте изменяющие операции против production-панели. Для локальной панели:

1. Создайте отдельный inbound и тестового пользователя с уникальным префиксом.
2. Проверьте вручную login, create, update, delete и повторный delete только для
   этого пользователя.
3. Убедитесь в панели, что созданный клиент появился на нужном inbound, затем
   импортируйте конфигурацию в изолированный клиент и проверьте соединение.
4. Удалите тестового клиента и проверьте, что импортированная конфигурация больше
   не предоставляет доступ.

Не записывайте URL панели, логин, пароль, API token или subscription URL в логи
и не добавляйте их в репозиторий.
