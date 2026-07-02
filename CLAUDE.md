# message-service

Direct messaging for Snaply. Go 1.22, port 8087, own Postgres DB `messages`. Trusts the `X-User-ID` header set by `api-gateway`.

## Layout

`cmd/main.go` → `internal/handler` (`conversation.go`, `message.go`, `routes.go`) → `internal/service` (`conversation_service.go`, `message_service.go`) → `internal/repository` (`postgres/conversation.go`, `postgres/message.go`) → `internal/model`. `internal/client` resolves usernames from `user-service`; `internal/wsclient` pushes real-time events through `api-gateway`'s internal hub endpoint.

## Endpoints

| Method | Path                                    | Description                                                  |
|--------|--------------------------------------------|------------------------------------------------------------------|
| GET    | /api/v1/conversations                      | Inbox, cursor paginated, sorted by last activity DESC             |
| POST   | /api/v1/conversations                      | `{participant_id}` → find-or-create, never duplicates              |
| GET    | /api/v1/conversations/{id}/messages        | Message history, cursor paginated, newest-first                    |
| POST   | /api/v1/conversations/{id}/messages        | Send a message; publishes `message.sent`, pushes `message.new`      |
| PUT    | /api/v1/conversations/{id}/read            | Upserts read receipt; publishes `message.read`, pushes `conversation.read` |
| DELETE | /api/v1/messages/{id}                      | Soft delete, sender only; publishes `message.deleted`, pushes `message.deleted` |
| GET    | /health                                     | Health check                                                        |

Typing indicators (`typing.start`/`typing.stop`) are **not** handled here — they're forwarded directly by `api-gateway`'s WebSocket hub with no DB write or Kafka publish, since round-tripping through this service and Kafka would be far too slow for something that fires on every keystroke.

## Conventions

- **`unique_participants_idx` index:** Postgres can't declare a table-level `UNIQUE` constraint directly on expressions, and it also won't let an expression-based unique index be promoted to a named constraint via `ADD CONSTRAINT ... USING INDEX` (that path only accepts plain-column indexes) — so this stays a plain `CREATE UNIQUE INDEX ... (LEAST(...), GREATEST(...))`. `FindOrCreate` targets it directly with `INSERT ... ON CONFLICT (LEAST(...), GREATEST(...)) DO NOTHING` (index inference by expression, not `ON CONSTRAINT`) — this is what makes it idempotent regardless of which caller is "participant one". See `migrations/000001_create_conversations.up.sql`.
- **Nullable columns (`last_message_id`, `last_message_at`, `media_url`, `deleted_at`)** are scanned through `sql.NullString`/`sql.NullTime` intermediates in `internal/repository/postgres` (`scanConversation`/`scanMessage`) rather than directly into `*uuid.UUID`/`*time.Time` struct fields — `database/sql` can't assign a `NULL` straight into those pointer-to-custom-type fields.
- **Conversation ordering** uses `COALESCE(last_message_at, created_at) DESC` so a conversation with no messages yet still sorts sensibly by creation time instead of always floating to the bottom (`NULL` sorts DESC-last in Postgres).
- **Unread count per conversation** (`MessageRepository.UnreadCount`, not part of a "core" schema-CRUD interface but required by the inbox response) counts messages from the other participant with `created_at` after the caller's `message_reads.last_read_message_id` timestamp — chosen because message IDs are random UUIDs (`gen_random_uuid()`), so they can't be compared for ordering; only `created_at` can.
- **Username resolution** (`internal/client/userclient.go`) is a plain HTTP call to `user-service`'s `POST /users/batch`, done once per inbox page (not per conversation) — same batching pattern the frontend uses elsewhere. TODO in that file: swap for gRPC once `user-service` exposes one.
- **Redis `online:{user_id}`** is checked before attempting a `message.new` WebSocket push, purely to skip a pointless HTTP round-trip to `api-gateway` when the recipient clearly isn't connected. `message.sent` is still published to Kafka unconditionally — `notification-service` is the one that actually decides whether the recipient needs a persisted `message_received` notification, based on its own online check at consume time.
- All Kafka publishes and WebSocket pushes happen in a `go func()` after the DB write commits and the HTTP response is prepared — a slow broker or a disconnected recipient must never delay the sender's request, mirroring `post-service`'s `post.created` publish pattern.

## Running

```bash
cd ../infra && make up
make migrate-up
make run
```

Defaults: `DATABASE_URL=postgres://snaply:snaply_secret@localhost:5432/messages?sslmode=disable`, `REDIS_ADDR=localhost:6379`, `KAFKA_BROKERS=localhost:29092`, `API_GATEWAY_INTERNAL_URL=http://localhost:8080`, `USER_SERVICE_URL=http://localhost:8081`, `INTERNAL_SECRET` must match `api-gateway`'s.
