# TripGo

TripGo — HTTP-сервис управления поездками на Go и PostgreSQL. Он поддерживает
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

## Документация

- [Лабораторная работа 1 — HTTP и PostgreSQL](docs/lab1/README.md)
- [Лабораторная работа 2 — архитектура, тестирование и observability](docs/lab2/README.md)
- [Лабораторная работа 3 — координаты, очередь и worker pool](docs/lab3/README.md)
- [Архитектура и направления зависимостей](docs/lab2/README.md#архитектура)
- [Результаты observability](docs/lab2/README.md#результат-observability)
