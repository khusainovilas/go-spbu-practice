# Movie Service

Два сервиса:

- `catalog-service` — HTTP/gRPC API, PostgreSQL, Redis-индекс и кэш поиска.
- `downloader-service` — скачивает новые фильмы с внешнего стенда.

Обмен между сервисами идёт через Kafka.

```text
                movie_download_tasks
catalog-service ─────────────────────► downloader-service
      ▲                                      │
      │           movie_downloaded           │
      └──────────────────────────────────────┘
      │                                      │
PostgreSQL, Redis                      фильм-стенд
```

## Алгоритм

1. `catalog-service` читает максимальный `id` из PostgreSQL (`0`, если таблица пуста).
2. Публикует задачу `{"last_id": N}` в `movie_download_tasks`.
3. `downloader-service` читает задачу, находит последний фильм на стенде и скачивает все `id` от `N+1` до последнего.
4. Каждый скачанный фильм публикуется в `movie_downloaded`.
5. `catalog-service` сохраняет фильм в PostgreSQL, обновляет Redis-индекс и сбрасывает кэш поиска.

## Docker Compose

Запуск:

```bash
docker compose up --build
```

Остановка:

```bash
docker compose down -v
```

API: `http://localhost:8080`.

Compose поднимает `catalog-service`, `downloader-service`, `postgres`, `redis` и `kafka` (Redpanda).

Если порт `8080` занят:

```bash
HTTP_PORT=18080 docker compose up --build
```

API будет доступен на `http://localhost:18080`.

Переопределить стенд для `downloader-service`:

```bash
MOVIE_BASE_URL=http://host.docker.internal:8081 docker compose up --build
```

Windows PowerShell:

```powershell
$env:MOVIE_BASE_URL = "http://host.docker.internal:8081"
docker compose up --build
```

Топики создаются автоматически при старте сервисов, если их ещё нет.

## Kafka

Топики:

| Топик | Producer | Consumer | DLQ |
|---|---|---|---|
| `movie_download_tasks` | `catalog-service` | `downloader-service` | `movie_download_tasks_dlq` |
| `movie_downloaded` | `downloader-service` | `catalog-service` | `movie_downloaded_dlq` |

Группы consumer:

```text
catalog-service
downloader-service
```

Контракт `movie_download_tasks`:

```json
{"last_id": 0}
```

`last_id` — максимальный `id` фильма в PostgreSQL на момент запуска.

Контракт `movie_downloaded`:

```json
{"id": 1, "title": "Solaris", "year": 1972, "director": "Andrei Tarkovsky"}
```

Если стенд вернул дополнительные поля из ДЗ 8 (`genre`, `duration_minutes`, `wikidata_id`, `poster_image_url`, `ratings`), они также передаются в сообщении.

Надёжность:

- при временной ошибке обработчик повторяется до 3 раз с небольшой задержкой;
- после исчерпания попыток исходное сообщение публикуется в DLQ;
- offset коммитится только после успешной обработки или после записи в DLQ;
- `catalog-service` коммитит offset только после записи фильма в PostgreSQL, обновления индекса Redis и сброса кэша;
- повторная обработка фильма не создаёт дубль: `INSERT ... ON CONFLICT (id) DO UPDATE`.

## Веб-интерфейс

Форма поиска:

```text
http://localhost:8080/
```

Результаты:

```text
http://localhost:8080/results?q=Apollo
```

HTML использует существующий поиск `service.Search`, Redis-индекс и PostgreSQL.

Демонстрация:

![Веб-интерфейс](docs/demo.gif)

## Kubernetes

Сборка образов:

```bash
docker compose build catalog-service downloader-service
```

или:

```bash
docker build -t catalog-service:latest .
docker build -f Dockerfile.downloader -t downloader-service:latest .
```

Для kind:

```bash
kind create cluster
kind load docker-image catalog-service:latest
kind load docker-image downloader-service:latest
```

Применение манифестов:

```bash
kubectl apply -f k8s/
kubectl rollout status deployment/catalog-deployment
kubectl rollout status deployment/downloader-deployment
```

Проверка:

```bash
kubectl get pods
kubectl get pods -l app=catalog
```

Ожидаются две реплики каталога:

```text
NAME                                  READY   STATUS    RESTARTS   AGE
catalog-deployment-7f8b9c6d4d-2xk9p   1/1     Running   0          60s
catalog-deployment-7f8b9c6d4d-9v7qm   1/1     Running   0          60s
```

Доступ к API:

```bash
kubectl port-forward service/catalog-service 8080:8080
```

В другом терминале:

```bash
curl http://127.0.0.1:8080/search?q=Apollo
```

Изменение числа реплик:

```bash
kubectl scale deployment catalog-deployment --replicas=3
```

Переопределить стенд в Kubernetes:

```bash
kubectl set env deployment/downloader-deployment MOVIE_BASE_URL=http://host.docker.internal:8081
```

Удаление ресурсов:

```bash
kubectl delete -f k8s/
```

## Тесты

```bash
go test ./...
go test -coverpkg=./... -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
```

Интеграционные тесты PostgreSQL используют `DATABASE_URL`. Если переменная не задана, они пропускаются.

## Переменные окружения

| Переменная | Сервис | Обязательна | По умолчанию |
|---|---|---|---|
| `MOVIE_BASE_URL` | `downloader-service` | нет | `https://homeworksite.site` |
| `HTTP_ADDR` | `catalog-service` | нет | `:8080` |
| `GRPC_ADDR` | `catalog-service` | нет | `:9090` |
| `DATABASE_URL` | `catalog-service` | да | — |
| `REDIS_ADDR` | `catalog-service` | да | — |
| `KAFKA_BROKERS` | оба сервиса | да | — |

Миграции применяются автоматически при старте `catalog-service` из `internal/adapter/postgres/migrations`.

Порядок старта `catalog-service`: миграции → построение индекса → запуск consumer → отправка задачи → HTTP/gRPC.

## Дополнительные поля

Миграция `002_add_movie_details.sql` добавляет nullable-колонки:

```text
genre
duration_minutes
wikidata_id
poster_image_url
ratings
```

Поля могут отсутствовать или быть `NULL`. В JSON они добавляются, если заполнены.

## Индекс

Ключ:

```text
search:index:<слово>
```

Тип: Redis SET с id фильмов. TTL нет.

Слова берутся из `title` и `director`, приводятся к нижнему регистру и разбиваются регулярным выражением `[\p{L}\p{N}]+`.

При старте индекс перестраивается из PostgreSQL. После сохранения фильма из Kafka индекс обновляется, а кэш поиска сбрасывается.

## Поиск

```http
GET /search?q=...
```

- `q` обрезается по краям;
- пустой `q` → `400`;
- id ищутся в Redis, фильмы читаются из PostgreSQL по этим id;
- нет совпадений → `200` и `[]`;
- поиск регистронезависимый, по целым словам, без морфологии и подстроки;
- для нескольких слов используется **AND** через `SINTER`.

Пример: `q=Wes Anderson` найдёт фильм, у которого есть и `Wes`, и `Anderson`.

## Кэш

Ключ:

```text
search:cache:<q после trim>
```

Значение: полный JSON-ответ. TTL — `3600` секунд.

При чтении из кэша TTL не продлевается. Кэш сбрасывается при перестройке индекса и после сохранения нового фильма из Kafka.

## Примеры

```bash
curl "http://localhost:8080/last-movie"
curl "http://localhost:8080/load-movies?from=1&to=3"
curl "http://localhost:8080/search?q=Apollo"
curl "http://localhost:8080/search?q=Solaris"
curl "http://localhost:8080/search?q=Tarkovsky"
curl "http://localhost:8080/search?q=SOLARIS"
curl "http://localhost:8080/search?q=unknown"
```
