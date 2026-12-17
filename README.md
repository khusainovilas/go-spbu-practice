# Movie Service

HTTP/gRPC сервис фильмов. PostgreSQL — основное хранилище. Redis — обратный индекс и кэш поисковых ответов. Внешний фильм-стенд используется только для синхронизации при старте.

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

gRPC: `127.0.0.1:19090`.

Мониторинг:

- Prometheus: `http://localhost:9090`
- Grafana: `http://localhost:3000` (`admin` / `admin`, локально также включён anonymous admin)
- Loki: `http://localhost:3100`

Порты мониторинга можно переопределить через `PROMETHEUS_PORT`, `LOKI_PORT`, `GRAFANA_PORT`.

Если порт `8080` занят, его можно изменить:

```bash
HTTP_PORT=18080 docker compose up --build
```

Тогда API будет доступен на `http://localhost:18080`.

Compose поднимает `catalog-service`, `postgres`, `redis`, `prometheus`, `loki`, `alloy` и `grafana`. Приложение стартует после healthcheck PostgreSQL и Redis.

Переопределить `MOVIE_BASE_URL`:

```bash
MOVIE_BASE_URL=http://host.docker.internal:8081 docker compose up --build
```

Windows PowerShell:

```powershell
$env:MOVIE_BASE_URL = "http://host.docker.internal:8081"
docker compose up --build
```

## Веб-интерфейс

Форма поиска:

```text
http://localhost:8080/
```

Результаты:

```text
http://localhost:8080/results?q=Solaris
```

Форма отправляет `GET /results?q=...`. HTML-страница использует существующую логику поиска: Redis-индекс и PostgreSQL.

Демонстрация:

![Веб-интерфейс](docs/demo.gif)

## Мониторинг

Приложение пишет структурированные JSON-логи (`slog`) в stdout.

Request ID:

- HTTP: заголовок `X-Request-ID`; если не передан — генерируется, возвращается в ответе и попадает во все логи запроса;
- gRPC: metadata `x-request-id`; возвращается в response headers.

Метрики:

```http
GET /metrics
```

Prometheus собирает их каждые 5 секунд с job `catalog`.

Основные метрики:

- HTTP: `http_requests_total`, `http_errors_total`, `http_request_duration_seconds`;
- gRPC: `grpc_requests_total`, `grpc_errors_total`, `grpc_request_duration_seconds`;
- фильм-стенд: `stand_requests_total`, `stand_errors_total`, `stand_request_duration_seconds`;
- PostgreSQL: `postgres_requests_total`, `postgres_errors_total`, `postgres_request_duration_seconds`;
- Redis: `redis_requests_total`, `redis_errors_total`, `redis_request_duration_seconds`;
- бизнес-метрики: `movie_searches_total{result="found|empty"}`, `movies_loaded_total`, `movie_load_errors_total`, `catalog_sync_total`, `catalog_sync_duration_seconds`, `movies_in_catalog`, `movies_by_year`;
- Go runtime и процесс: стандартные `go_*`, `process_*`.

Логи в JSON содержат `time`, `level`, `msg`, `request_id` и поля события: `search` (`query`, `results`, `empty`), `movie_loaded` (`movie_id`, `title`, `year`, `director`), `catalog_last_movie`, `stand_request`, `postgres_request`, `redis_request`, `http_request`, `grpc_request`.

Поисковый текст и данные отдельных фильмов находятся только в логах Loki, а не в labels Prometheus.

Grafana dashboards (provisioning автоматический, файлы в `observability/grafana`):

| UID | Дашборд |
|---|---|
| `movie-searches` | Поисковые запросы: RPS, доля пустых, популярные запросы Loki, последние запросы |
| `movie-loading` | Загрузка фильмов: загружено, ошибки, скорость, длительность синхронизации |
| `movie-catalog` | Каталог: фильмов в БД, распределение по годам, последний фильм через Loki |
| `api-overview` | API: HTTP RPS/latency/ошибки, gRPC RPS/ошибки |
| `infrastructure` | PostgreSQL и Redis: запросы, ошибки, latency p95 |
| `services-runtime` | `up`, uptime, CPU, память, goroutines, GC |

Скриншоты:

- [Поисковые запросы](docs/screenshots/searches.png)
- [Загрузка фильмов](docs/screenshots/movie-loading.png)
- [Каталог](docs/screenshots/catalog.png)
- [API](docs/screenshots/api.png)
- [PostgreSQL и Redis](docs/screenshots/infrastructure.png)
- [Сервисы и runtime](docs/screenshots/services.png)

## Kubernetes

Сборка образа:

```bash
docker compose build catalog-service
```

или:

```bash
docker build -t catalog-service:latest .
```

Для kind:

```bash
kind create cluster
kind load docker-image catalog-service:latest
```

В Docker Desktop Kubernetes образ `catalog-service:latest` доступен локально.

Применение манифестов:

```bash
kubectl apply -f k8s/
kubectl rollout status deployment/catalog-deployment
```

Проверка реплик:

```bash
kubectl get pods -l app=catalog
```

Ожидаются две готовые реплики:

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
curl http://127.0.0.1:8080/last-movie
```

Пример успешного ответа:

```json
{"id":3,"title":"The Grand Budapest Hotel","year":2014,"director":"Wes Anderson"}
```

Изменение числа реплик:

```bash
kubectl scale deployment catalog-deployment --replicas=3
```

Переопределить стенд в Kubernetes:

```bash
kubectl set env deployment/catalog-deployment MOVIE_BASE_URL=http://host.docker.internal:8081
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

Тесты observability проверяют request ID, JSON-логи, `/metrics`, бизнес-метрики и gRPC interceptor.

## Переменные окружения

| Переменная | Обязательна | По умолчанию |
|---|---|---|
| `MOVIE_BASE_URL` | нет | `https://homeworksite.site` |
| `HTTP_ADDR` | нет | `:8080` |
| `DATABASE_URL` | да | — |
| `REDIS_ADDR` | да | — |
| `GRPC_ADDR` | нет | `:9090` |

Миграции применяются автоматически при старте из `internal/adapter/postgres/migrations`.

Порядок старта: миграции → синхронизация фильмов → построение поискового индекса → HTTP/gRPC.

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

Индекс полностью перестраивается при каждом старте:

1. удаляются старые ключи `search:index:*`;
2. удаляется кэш `search:cache:*`;
3. все фильмы читаются из PostgreSQL;
4. индекс записывается заново.

## Поиск

```http
GET /search?q=...
```

- `q` обрезается по краям;
- пустой `q` → `400`;
- id ищутся в Redis, фильмы читаются из PostgreSQL по этим id;
- нет совпадений → `200` и `[]`;
- поиск регистронезависимый, по целым словам, без морфологии и подстроки.

Для нескольких слов используется **AND**: через `SINTER` остаются фильмы, содержащие все слова.

Пример: `q=Wes Anderson` найдёт фильм, у которого есть и `Wes`, и `Anderson`.

## Кэш

Ключ:

```text
search:cache:<q после trim>
```

Значение: полный JSON-ответ. TTL — `3600` секунд.

При чтении из кэша TTL не продлевается. Кэш сбрасывается при перестройке индекса.

## Примеры

```bash
curl "http://localhost:8080/last-movie"
curl "http://localhost:8080/load-movies?from=1&to=3"
curl "http://localhost:8080/search?q=Solaris"
curl "http://localhost:8080/search?q=Andrei"
curl "http://localhost:8080/search?q=Tarkovsky"
curl "http://localhost:8080/search?q=SOLARIS"
curl "http://localhost:8080/search?q=Wes%20Anderson"
curl "http://localhost:8080/search?q=unknown"
```
