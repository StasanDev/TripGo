# TripGo

TripGo — HTTP- и gRPC-сервис управления поездками на Go и PostgreSQL. Он поддерживает
создание, получение и завершение поездки, идемпотентные запросы на создание и
историю изменения статусов. Сервис сохраняет координаты, отдаёт маршрут и
запрашивает свежую координату через Push Service.

Текущая версия разделена на domain, usecase, transport, repository и
infrastructure, покрыта unit- и интеграционными тестами и экспортирует логи,
метрики и трейсы через OpenTelemetry.

## Быстрый запуск

Нужны Go `1.27.1`, GNU Make, Docker и `tripgoctl`. Команды выполняются из корня
репозитория.

```bash
tripgoctl cluster start
tripgoctl environment start
tripgoctl connect
make migrate
make run SERVICE_VERSION=local
```

`tripgoctl environment start` создаёт локальный `.env`. `tripgoctl connect`
показывает адреса PostgreSQL, Push Service и сервисов телеметрии. Пример
конфигурации для самостоятельного запуска приведён в [.env.example](.env.example).

## Генерация кода

Установи Buf и запусти `make generate` из корня репозитория. Команда обновляет
Go-код из OpenAPI и protobuf-контрактов и перегенерирует моки. Плагины для
генерации protobuf указаны в `go.mod` и запускаются через `go tool`.

## Транспорт Push Service

По умолчанию `PUSH_TRANSPORT=grpc`. Приложение использует `PUSH_GRPC_ADDR`
из окружения курса и переиспользует одно gRPC-соединение. Для HTTP укажи
`PUSH_TRANSPORT=http` и `PUSH_HTTP_URL`, например `make run PUSH_TRANSPORT=http`
с адресом из `.env`. Для обоих транспортов `PUSH_REQUEST_TIMEOUT` задаёт
таймаут одного запроса (по умолчанию `1s`).

Воркер пишет одно предупреждение о сбое Push Service. Для gRPC код виден в
поле `error` этого лога и в атрибуте `rpc.grpc.status_code` метрики
`rpc.client.duration`.

## Документация

- [Лабораторная работа 1 — HTTP и PostgreSQL](docs/lab1/README.md)
- [Лабораторная работа 2 — архитектура, тестирование и observability](docs/lab2/README.md)
- [Лабораторная работа 3 — координаты, очередь и worker pool](docs/lab3/README.md)
- [Лабораторная работа 4 — gRPC и события](docs/lab4/README.md)
- [Архитектура и направления зависимостей](docs/lab2/README.md#архитектура)
- [Результаты observability](docs/lab2/README.md#результат-observability)
