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

Если порт `8080` занят, его можно изменить:

```bash
HTTP_PORT=18080 docker compose up --build
```

Тогда API будет доступен на `http://localhost:18080`.

Compose поднимает `catalog-service`, `postgres` и `redis`. Приложение стартует после healthcheck PostgreSQL и Redis.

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
