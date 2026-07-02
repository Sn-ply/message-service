# message-service

Direct messaging for Snaply — conversations, messages, read receipts. Publishes Kafka events consumed by `notification-service`; real-time delivery goes through `api-gateway`'s WebSocket hub.

## Environment Variables

| Variable                     | Default                                                                     | Description                                    |
|-------------------------------|-------------------------------------------------------------------------------|---------------------------------------------------|
| `DATABASE_URL`                 | `postgres://snaply:snaply_secret@localhost:5432/messages?sslmode=disable`    | PostgreSQL connection string                       |
| `REDIS_ADDR`                   | `localhost:6379`                                                              | Redis address                                       |
| `REDIS_PASSWORD`               | —                                                                              | Redis password                                      |
| `KAFKA_BROKERS`                 | `localhost:29092`                                                             | Comma-separated Kafka broker list                    |
| `API_GATEWAY_INTERNAL_URL`      | `http://localhost:8080`                                                        | Base URL for api-gateway's internal ws endpoint      |
| `USER_SERVICE_URL`              | `http://localhost:8081`                                                        | Base URL for resolving usernames                     |
| `INTERNAL_SECRET`               | dev default (change in production)                                            | Shared secret for `X-Internal-Secret` header         |
| `SERVER_PORT`                   | `8087`                                                                          | HTTP listen port                                     |

## Endpoints

| Method | Path                                  | Description                        |
|--------|------------------------------------------|----------------------------------------|
| GET    | /api/v1/conversations                    | Inbox list, cursor paginated            |
| POST   | /api/v1/conversations                     | Find-or-create a conversation           |
| GET    | /api/v1/conversations/{id}/messages       | Message history, cursor paginated       |
| POST   | /api/v1/conversations/{id}/messages       | Send a message                          |
| PUT    | /api/v1/conversations/{id}/read           | Mark conversation read up to a message  |
| DELETE | /api/v1/messages/{id}                     | Soft delete own message                 |
| GET    | /health                                    | Health check                             |

## Running Locally

```bash
cd ../infra && make up
make migrate-up
make run
```

## Running Standalone

```bash
docker compose up --build
```
