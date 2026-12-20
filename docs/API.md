# NoCodeREST Lite — API and table decisions

Filled in from the qref Table Spec and REST API Spec skeletons.
Rules cited as T-n (table) and R-n (REST).

```text
TABLE SPEC FOR: NoCodeREST Lite platform tables   Version: 0.1   Date: 2026-12-20

1. DECISIONS
Name style:            snake_case, at most 40 characters
ID format:             opaque random hex, never reused (T-7)
System fields:         id, created_at, updated_at, revision; platform-owned (T-6)
Time format:           RFC 3339, UTC (T-8)
Types allowed:         text, integer, choice, bounded JSON (payload, 256 KB cap, T-12)
Text limit:            names 240; payload bounded by request cap
Money:                 not used; exact numbers never travel as floats (T-11)
Empty values:          required means present; optional may be empty string
Defaults:              literals only, applied when a field is left out (T-13)
Uniqueness scope:      idempotency key unique per source; key hash unique
Abilities:             filter only on declared fields: project, type, status (T-16);
                       undeclared abilities refused (T-17); no caller queries
Relations:             none in phase 1
Deleting (retention):  events kept; retention/compaction is an explicit later policy,
                       never silent deletion. Keys are revoked, not deleted
Changing a definition: schema migrations in the binary, idempotent, versioned
Tenancy:               one owner; project scopes names and keys
Access:                default no access (T-26); scoped keys for machines,
                       verified external identity for humans, scopes decided locally
Sensitive fields:      key_hash — never logged, never searchable (T-15);
                       payloads never written to logs (R-42)
Limits:                payload 256 KB; page 20 default, 50 max; 600 req/min per credential
Guarantees:            one write to one record all-or-nothing (T-34); constraints checked
                       before acknowledgement (T-36); acknowledged writes survive restart
                       (SQLite WAL, T-39). NOT guaranteed: multi-record transactions,
                       exactly-once handler execution (handlers must be idempotent;
                       replay is safe by idempotency key)
Platform limits:       single-writer SQLite; bounded workers; Postgres is the documented exit

2. TABLES
events: id, created_at, updated_at, revision, project, type (choice:
  webhook|cron|manual), source, status (choice: pending|running|done|dead),
  payload (bounded JSON), idempotency_key, body_hash, attempts,
  next_attempt_at, last_error. Filter: project, type, status. Sort: newest
  first, seq tie-break (R-21).
api_keys: id, name, project, scopes, key_hash (sensitive), created_at, revoked_at.
job_state: job_id, last_fired_at.

3. CHANGES
A breaking schema change ships as a numbered migration with a pre-upgrade
DB backup; rollback is the previous binary plus that copy.
```

```text
API SPEC FOR: NoCodeREST Lite   Version: 0.1   Date: 2026-12-20
Builds on the table decisions above.

1. DECISIONS
Address and version:   /api/v1/{resource}; webhooks at /hooks/{endpoint} (R-1, R-30)
Resource names:        plural nouns: events, jobs; singular /me
Operations and methods: POST create/act, GET read (never changes anything, R-2)
Answer envelope:       { "data": ... }; lists add "page" {next_cursor, has_more, page_size} (R-5, R-6)
Error shape:           { "error": { code, message, details, request_id, retryable } } (R-12);
                       clients branch on code, never message (R-13)
Status codes:          200, 202 accepted async work (R-4), 400 malformed/unknown parameter,
                       401 no/bad credential, 403 scope, 404, 409 idempotency conflict,
                       413 payload too large, 422 invalid value, 429 rate limited, 5xx server (R-15)
Retrying:              Idempotency-Key on webhook creates; same key+body returns the
                       original, same key+different body is 409 (R-25, R-26)
Concurrent changes:    revision on every record; If-Match arrives with table writes (phase 3)
Paging:                opaque cursor tied to query + snapshot, 20 default / 50 max (R-17, R-18);
                       changed query with an old cursor fails (R-20)
Search, filter, sort:  filter.project, filter.type, filter.status only; unknown
                       parameters refused (R-22, R-23)
Partial change:        PATCH merge arrives with tables (phase 3, R-7)
Long work:             202 with the event record to poll via GET /api/v1/events (R-4)
Bulk:                  not in version 1
Credentials:           named scoped keys, shown once, stored hashed, revocable (R-34);
                       no master key (R-35); Firebase/OIDC JWT verified for humans,
                       provider roles ignored (R-37); headers only, never query strings
Browsers (CORS):       none; the API is not called from browsers in phase 1
Rate limits:           600/min per credential, 429 with Retry-After (R-40)
Retiring a version:    Deprecation/Sunset headers before VERSION_RETIRED (R-32)
Caching:               ETag/If-None-Match arrives with table reads (phase 3)
Description:           GET /api/v1/openapi.json (R-45); GET /api/v1/me capabilities (R-46)
Tracing:               X-Request-Id on every response (R-14)
Platform limits:       TLS terminated in front; plain HTTP on internal port 3000

2. RESOURCES
| Resource | Operations | Who may use it |
| hooks/{endpoint} | POST | sender with HMAC signature where configured |
| events | GET list, POST {id}/replay | events.read / events.write |
| jobs | GET list, POST {id}/run | jobs.read / jobs.run |
| me | GET | any verified credential |
| metrics | GET | ops.read |
| healthz | GET | anyone, no data (R-43) |

3. LIMITS
Page size default and maximum: 20 and 50
Largest request: 256 KB
Requests per minute: 600 per credential

4. ERRORS SPECIFIC TO THIS API
| Code | Status | When |
| BAD_SIGNATURE | 401 | webhook HMAC did not verify |
| IDEMPOTENCY_CONFLICT | 409 | key reused with a different body |
| PAYLOAD_TOO_LARGE | 413 | body over 256 KB |
| UNKNOWN_PARAMETER | 400 | undeclared query parameter |
| BAD_CURSOR | 400 | cursor malformed or for another query |
| RATE_LIMITED | 429 | over 600/min for this credential |

5. CHANGES
Announced in GitHub releases. A retired version keeps answering until its
Sunset date, then answers VERSION_RETIRED.
```

## Design

The one HTML surface (status page at `/`) follows design.eknath.dev:
token variables only, dark default with light from the same names, Manrope
headings / DM Sans text, pill button, card corner, plain words, visible
focus, one column under 600px. No dashboard in phase 1; the console is
phase 4 and will use the shared components.
