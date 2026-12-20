# NoCodeREST Lite — spec and plan

Spec and plan — 2026-12-20.
Working name: **NoCodeREST Lite** (the lite/personal revival of NoCodeREST).
Tracking issue: https://github.com/Eganathan/EK-CommandCenter/issues/5

> **Relationship note (one, then done):** this is the NoCodeREST platform,
> not log.eknath.dev. The unified log (EK-CommandCenter#4) is a separate
> project that may *consume* events from this platform later. Nothing in
> this spec depends on it, and the log's design does not live here.

## The idea in one paragraph

One lean program that runs anywhere — a ~$18/year NAT VPS today, a better
VPS or a home PC tomorrow — and gives one owner a personal backend:
**declared tables with a REST API (NoCodeREST), webhooks in, cron jobs,
and every event and outcome recorded.** Webhooks and cron are the same
primitive from two directions: an event happens → a handler runs → the
outcome is logged. Anyone can clone it and run their own, like Hopper.
Personal-mode first: one owner, one identity across all his projects,
scoped keys for machines, no multi-tenancy until real users demand it.

Context: 2 GB NAT VPS (natvps.cc, ~$18/year), Debian, `vps.eknath.dev`,
internal port 3000, provider Auto-TLS. The provider may change; nothing in
the design may depend on it. Sheets + Apps Script stays the BYOB tier for
basic/user-owned things; this box is for complex always-on things.

## Constraints (named by Eknath, 2026-12-20)

1. **Portable.** Changing VPS provider (or moving to a home PC) must not
   break functionality. No provider-specific features in code.
2. **Generic.** Anyone can clone and use it on the same or a better VPS,
   or locally as a PC server. One command to run.
3. **Simple, solid, upgradable.** Easy to learn, less complex, upgrades via
   GitHub releases, data retention and sustainability designed in.

## Principles

| # | Principle | What it means |
|---|-----------|---------------|
| 1 | The provider is replaceable | One binary + one SQLite file + config in git = the whole platform. Move = copy, start, done. Rehearsed before it is needed. |
| 2 | Event log first | Every webhook, cron run and outcome is appended to the log before anything acts on it. The log is the source of truth for what happened. |
| 3 | Accept fast, work async | Webhook ingest verifies, appends, returns 200 in milliseconds. Handlers run from the queue, never in the request path. |
| 4 | Idle until something arrives | Event-driven: one listener, parked goroutines, cron as a timer (never polling), workers wake → drain → sleep. Near-zero idle CPU; idle RAM ~8–20 MB is fine and not worth obsessing over. |
| 5 | Definitions are data/files, never code | Endpoints, jobs and tables are declared in plain config files in git (Keel-style). The DB holds events, rows and state — not definitions you'd cry over losing. |
| 6 | One identity, per-project permission | Humans sign in once with an external auth provider; the platform verifies the token and decides what that identity may do in each project. Machines use scoped keys. |
| 7 | Personal-mode first | One owner. Organizations/members/allowances from the archived prototype stay archived until demanded. |
| 8 | Boring tech | Go stdlib-first, SQLite WAL, systemd. No broker, no container requirement, no database server. |
| 9 | No lock-in to your own tool | Export everything (JSON/CSV) anytime; retention/compaction are explicit policies, never silent deletion. |
| 10 | Nothing precious only on the box | The DB file backs up off-box on a schedule; restore is tested, not hoped. |

## Decisions

| Decision | Default | Alternatives / notes |
|----------|---------|----------------------|
| Language | **Go** — single static binary, builds in seconds, instant startup, goroutines fit webhook fan-out + cron workers, stdlib HTTP is enough, AI writes and reviews it well. Idle RAM ~8–20 MB for a minimal listener; squeeze only if free (`GOMEMLIMIT`/`GOGC`), never at the cost of complexity | Rust: leaner/faster, AI can iterate against the compiler, but slower iteration and higher review burden at 3am. Ktor/Kotlin: home language, one factory stack, but JVM idle ~120–180 MB. Contract/API stays language-neutral so this can change. |
| Storage | **SQLite single file, WAL mode**, data layer behind an interface | Postgres only if multi-writer/multi-tenant ever arrives; API contract unchanged. (Earlier NoCodeREST rebuild note proposed Postgres — this spec revisits that: for personal-mode, file beats server. Open decision to confirm.) |
| TLS | Terminated in front: provider Auto-TLS proxy today, Caddy or Cloudflare elsewhere. App speaks plain HTTP on internal port 3000, trusts `X-Forwarded-Proto/For` from the front proxy only | Public API is HTTPS; the internal hop never leaves the box. App never handles certificates — a portability feature. |
| Auth (humans) | **External provider issues, platform verifies.** Firebase Auth ID tokens verified by JWT public-key verification (signature, expiry, audience; keys cached) — no Admin SDK, no secret on the box. Firebase UID mapped in SQLite to per-project permissions/scopes. **Pluggable OIDC verifiers** so Firebase can be swapped for any OIDC provider by config, not code | One login for all personal projects (console, future dashboards, companion apps); authorization is per project, decided here. Passkeys/TOTP possible later as another verifier resolving to the same internal principal. |
| Auth (machines) | Scoped, named API keys shown once, stored hashed; per project (Dhanika, Tools, Threads, Play…), rotatable, revocable | Agents and services never share the human identity. Keys never in query strings. |
| Email / OTP | **None sent from the box** — mail ports blocked, shared-IP reputation. Signup/OTP/password-reset belong to the auth provider | Optional HTTPS relay integration (Resend/Brevo free tier) if email is ever needed; Telegram for notifications to the owner. |
| Config format | **Open** — TOML vs YAML vs JSON | Plain files in git either way. Decide before phase 1. |
| Handler model | **Open** — built-in handlers vs HTTP callbacks vs plugins | Recommendation: built-in + HTTP callback first; plugins only if demanded. |
| Name | **NoCodeREST Lite** (working name) | Rename only if it graduates beyond personal-mode. |

## Provider reality (design for it, don't discover it)

The NAT VPS is a replaceable claw with excellent economics, not a foundation:

- **Shared CPU:** burst is fine, sustained 100% gets throttled or warned.
  This workload (ingest, cron, SQLite, small API) is ~1–5% of the box on a
  busy day; design handlers to be short and queued, never long-running.
- **LXC restrictions:** shared kernel, some syscalls limited, Docker may
  need enabling, `ufw` may not fully work — forwarded ports + provider
  routing are the real firewall. No custom kernel anything.
- **Uptime 99–99.9%, not five nines:** host reboots happen. The binary must
  restart cleanly under systemd, catch up or explicitly skip missed cron
  runs per job policy, and resume the event queue without loss or dupes
  (idempotency keys make replay safe).
- **Provider survival:** tiny providers fold, get acquired, change terms.
  Portability (principle 1) plus off-box backups plus a rehearsed move is
  the mitigation, not hope.
- **Shared IP reputation:** a neighbour's spam can blocklist the IP.
  Irrelevant because mail stays off the box and nothing here needs a
  pristine IP.
- **Hard limits:** 2 GB RAM, disk, bandwidth cap, forwarded-port count,
  mail ports blocked. RAM discipline matters; everything else is headroom.

Stretch verdict: 24×7 for years is realistic for this workload, provided
nothing precious lives only there and the move is rehearsed.

## Modules

1. **Ingest** — webhook receiver: route per endpoint, signature verification
   (HMAC where the sender supports it), idempotency-key dedupe, append
   event, 200 fast. Payload size caps, per-key rate limits.
2. **Scheduler** — cron definitions from config; a timer, not a polling
   loop; due jobs become time events in the same log/queue; missed-run
   policy (skip vs catch-up) per job; jitter to avoid thundering herds.
3. **Workers** — bounded-parallelism pool; parked when idle, wake on event,
   drain, sleep. Retries with exponential backoff; dead-letter table;
   replay any event from the log.
4. **Tables (NoCodeREST core)** — declared tables/fields, publish immutable
   versions (v1, v2…), `/api/v{version}/{project}/{table}`, declared
   search/filter/sort only, idempotent creates, `If-Match` updates, signed
   cursors, one error shape. Definitions are data, never code; no user SQL.
5. **Auth & keys** — pluggable token verifiers (Firebase/OIDC JWT) resolving
   to an internal principal; UID → per-project scopes in SQLite; scoped
   hashed API keys for machines/agents; rotation and revocation.
6. **Event log & query** — query API by project, type, actor, time, status.
   (A consumer such as the unified log can read from here later; building
   that consumer is out of scope for this spec.)
7. **Ops** — `/healthz`, basic metrics (queue depth, last run per job, DB
   size, idle/active state), structured logs, schema migrations inside the
   binary, pre-upgrade automatic DB backup, retention/compaction job,
   scheduled off-box backup.

## API surface (draft)

- `POST /hooks/{endpoint}` — webhook ingest (signature + idempotency)
- `POST /api/v{n}/{project}/{table}` + GET/PATCH/DELETE — tables
- `GET /api/events?project=&type=&since=&cursor=` — event log query
- `GET /api/jobs`, `POST /api/jobs/{id}/run` — cron inspection/manual run
- `GET /api/me` — who the verified token/key is, and its scopes per project
- `POST /api/keys`, `DELETE /api/keys/{id}` — scoped key management (owner)
- `GET /healthz`, `GET /metrics` — ops
- One error shape everywhere; bearer token or API key in headers only.

## Flows

### Webhook
```mermaid
sequenceDiagram
  Sender->>Platform: POST /hooks/github (signed)
  Platform->>Platform: verify signature, dedupe idempotency key
  Platform->>Log: append event (pending)
  Platform-->>Sender: 200 (ms)
  Workers->>Log: claim event
  Workers->>Handler: run
  Handler-->>Log: outcome (ok / retry / dead-letter)
```

### Auth (human, one login for all projects)
App signs user in with Firebase Auth → app sends ID token as bearer →
platform verifies JWT against Google's public keys (cached) → UID looked
up in SQLite → per-project scopes attached to the request. No secret on
the box, no session store, provider swappable via OIDC config.

### Cron
Timer fires → due job becomes a time event in the same log → same worker
path as webhooks. One retry/dead-letter/replay system for both. After a
reboot, missed runs follow each job's skip/catch-up policy.

### Upgrade
Download new binary from GitHub release (checksum verified) → stop service →
binary backs up DB file → runs schema migrations → start → `/healthz` green.
Rollback = previous binary + pre-upgrade DB copy.

### Move provider
Copy binary + DB file + config to new host → point DNS → start. No provider
APIs, no NAT tricks in code; TLS is whoever is in front. Target: under
30 minutes, rehearsed once before it is needed.

### Backup / restore
Scheduled copy of DB file off-box (config already in git) → restore = place
file, start binary. Restore tested on a schedule, not assumed.

## Phased plan

- **Phase 0 — Harden the box.** Follow the updated blog article: SSH keys
  only, sudo user, unattended-upgrades, fail2ban, swap, journal caps,
  snapshot. Done: port-3000 smoke test green over HTTPS, snapshot taken.
- **Phase 1 — Event log + webhook receiver + one real integration.**
  Go binary, SQLite WAL, ingest → log → one handler (e.g. GitHub webhook →
  Telegram notification), scoped key auth. Done: a real external event
  lands, is logged, handled, replayable; idle CPU ~0, idle RAM in budget.
- **Phase 2 — Cron.** Job definitions in config, timer-based scheduler,
  manual run, missed-run policy. Done: one real job (e.g. daily site/tool
  check) running unattended for a week, outcomes in the log, reboot-safe.
- **Phase 3 — Tables + human auth.** Declared tables, publish versions,
  idempotent creates; Firebase token verification + UID→scopes mapping;
  first real table serving one of his projects. Done: signed-in app reads/
  writes its project data with the same login as everything else; machine
  keys still work; wrong-project access is denied and logged.
- **Phase 4 — Console (read-mostly).** Small web UI over events, jobs,
  tables, keys — owner-only via the same auth. Done: daily operation
  without SSH; no write path that bypasses the API.
- **Phase 5 — Clone-and-run polish.** README quickstart (NAT VPS, better
  VPS, home PC), GitHub releases with checksums, upgrade/rollback and
  provider-move rehearsed, retention defaults documented. Done: a stranger
  (or future Eknath) clones and runs it in under 15 minutes from the
  README alone.

## Risks

- Scope creep into a Zapier/Airtable clone — the module list is the fence;
  new features must displace, not just add.
- Handler model chosen too clever (plugins) before real integrations exist.
- SQLite write contention if workers grow — bounded parallelism + single
  writer queue is the mitigation; Postgres is the documented exit.
- Tiny-provider risk — mitigated by portability rule + off-box backups;
  rehearsed move is part of phase 5, not an afterthought.
- Auth provider lock-in by accident — verifier interface + OIDC config from
  phase 3, UID mapping owned in SQLite, never Firebase-specific data shapes
  in tables.
- Security surface: public webhook endpoints — signature verification,
  scoped keys, rate limits, payload caps from phase 1, not retrofitted.

## Open decisions for Eknath

1. **Handler model.** Built-in handlers compiled in (simplest, Go-fast) vs
   HTTP callbacks vs plugins/scripts. Recommendation: built-in + HTTP
   callback first; plugins only if demanded.
2. **Config format.** TOML vs YAML vs JSON for endpoints/jobs/tables.
3. **SQLite confirmation** — this spec argues SQLite file for personal-mode;
   the earlier NoCodeREST rebuild note said Postgres. Confirm the revisit.
4. **Repo home** — new public repo (cloneable story) vs inside
   CommandCenter until phase 5. (Filing this spec itself: only when he
   says so.)
5. **Auth provider confirmation** — Firebase first, OIDC-pluggable; confirm
   no project needs email/OTP beyond what Firebase provides.

## Checklist (definition of done for v1)

- [ ] Binary + DB file + config move to a fresh host in <30 min, rehearsed
- [ ] Webhook ingest returns 200 in ms; handlers never run in request path
- [ ] Idle: one listener, ~0 CPU, workers asleep; wakes on event/timer only
- [ ] Every event/outcome in the log; replay and dead-letter work
- [ ] Cron jobs declared in git config; missed-run policy per job; reboot-safe
- [ ] Tables published as immutable versions; idempotent creates
- [ ] One human login (Firebase/OIDC verified, no secret on box); per-project
      scopes enforced; scoped hashed keys for machines
- [ ] Upgrade = replace binary; pre-upgrade backup automatic; rollback tested
- [ ] Off-box backup scheduled; restore tested
- [ ] Export all data as JSON/CSV; retention policy explicit
- [ ] README clone-and-run under 15 minutes (VPS or home PC)
