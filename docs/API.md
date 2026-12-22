# API reference

Paths are relative to your server. Bodies are JSON.

## Authentication

- `X-API-Key`: the owner key, or a project key limited to its project and
  scopes.
- `Authorization: Bearer <token>`: a Firebase ID token, when sign-in is set up.

No credential is needed for `GET /healthz`, the UI at `/ui/`, webhook
deliveries (checked their own way) and reads of public tables.

## Answers

Success is `{"data": ...}`; lists add `"page": {"next_cursor", "has_more",
"page_size"}`. Pass `cursor` to read on; `page_size` is 20 by default, 50 at
most.

An error is `{"error": {"code", "message", "details", "request_id",
"retryable"}}`. Branch on `code`.

| Status | Codes |
|---|---|
| 400 | `MALFORMED`, `UNKNOWN_PARAMETER`, `BAD_CURSOR` |
| 401 | `UNAUTHENTICATED`, `BAD_SIGNATURE` |
| 403 | `FORBIDDEN` |
| 404 | `NOT_FOUND` |
| 409 | `DUPLICATE`, `NAME_TAKEN`, `IDEMPOTENCY_CONFLICT`, `PUBLISH_BLOCKED`, `LATEST_VERSION` |
| 410 | `VERSION_RETIRED` |
| 412 | `REVISION_MISMATCH` |
| 413 | `PAYLOAD_TOO_LARGE` (256 KB), `STORE_FULL` |
| 422 | `VALIDATION_FAILED`, `CONFIRM_REQUIRED` |
| 429 | `RATE_LIMITED` (with `Retry-After`) |
| 500, 502 | `SERVER_ERROR`, `TELEGRAM_FAILED` |

## Tables

| Method and path | Does |
|---|---|
| `GET /api/v{n}/{project}/{table}` | list: `filter.<field>`, `search`, `sort`, `page_size`, `cursor` |
| `POST /api/v{n}/{project}/{table}` | create; `Idempotency-Key` makes retries safe |
| `GET`, `PATCH`, `DELETE .../{id}` | read, change, delete; `If-Match: "r3"` is optional |

Project keys need `data.read` or `data.write`. A signed-in person reaches a **personal** table (their own
rows) or a **shared** one (read all rows); anyone may read a **public** one. A
table can refuse API keys.

## Store

Under `/api/v1/projects/{project}/store`, with `store.read` or `store.write`.

| Method and path | Does |
|---|---|
| `GET` | collections |
| `GET`, `DELETE /{collection}` | list items (`prefix`), delete all |
| `GET`, `PUT`, `DELETE /{collection}/{key}` | one item; `PUT {"value": ..., "ttl": seconds}` |

## Events and jobs

| Method and path | Scope |
|---|---|
| `GET /api/v1/events` (`filter.project`, `filter.type`, `filter.status`) | `events.read` |
| `POST /api/v1/events/{id}/replay`, `DELETE /api/v1/events/{id}` | `events.write` |
| `GET /api/v1/jobs`, `POST /api/v1/jobs/{id}/run` | `jobs.read`, `jobs.run` |
| `GET /api/v1/metrics` | `ops.read` |
| `GET /api/v1/me` | any credential |

## Webhooks

`POST /hooks/{name}`, or `/hooks/{name}/{secret}` for a secret address
(`/telegram/commands` receives the bot's commands). A
signed sender puts `HMAC-SHA256(body)` in `X-Hub-Signature-256` or
`X-Signature`; Telegram sends `X-Telegram-Bot-Api-Secret-Token`.

## Owner

Projects, tables, webhooks, jobs, keys, settings, health, backup and the owner
key are managed under `/api/v1/` with the owner key; the UI uses these.
`GET /api/v1/projects/{project}/openapi.json` describes a project's tables.

## AI and announcements

`POST /api/v1/ai`, `POST /api/v1/ai/decide` and `POST /api/v1/announce` take a
key from **Settings**, **Sethu keys** (or a project key with that permission).
Their [OpenAPI description](https://raw.githubusercontent.com/Eganathan/sethu/master/docs/openapi.json) is one file to hand to an
agent; `GET /api/v1/openapi.json` leads to it.

## Limits

256 KB per request or item. 600 requests a minute per key, webhook or public
table. 25 MB per project for store and tables. Events are kept 7 days, at most
2,000 or 10 MB per project. The last three can be changed in Settings.
