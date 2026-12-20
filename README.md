# NoCodeRest-lite

NoCodeREST Lite: a portable personal platform — declared tables with a
REST API, webhooks in, cron jobs, and every event and outcome recorded.
One lean Go binary + one SQLite file + config in git; runs on a tiny NAT
VPS, a better VPS, or a home PC. Clone it and run your own, like Hopper.

**Status: phase 1 base code.** Event log, webhook ingest, workers with
retry/dead-letter/replay, cron scheduler, scoped API keys, Firebase token
verification. Tables arrive in phase 3. Full spec and phased plan:
[PLAN.md](PLAN.md). API and table decisions, filled in from the qref
Table Spec and REST API Spec: [docs/API.md](docs/API.md). Tracking issue:
[EK-CommandCenter#5](https://github.com/Eganathan/EK-CommandCenter/issues/5).

## Constraints

1. **Portable** — changing VPS provider must not break functionality.
   No provider-specific features in code.
2. **Generic** — anyone can clone and use it anywhere. One command to run.
3. **Simple, solid, upgradable** — easy to learn, upgrades via GitHub
   releases, data retention designed in.

Personal-mode first: one owner, one identity across all his projects
(external auth provider issues tokens, this platform verifies them),
scoped API keys for machines. Distinct from log.eknath.dev, which may
consume events from this platform later.

## Run it

```bash
go build -o nocoderest-lite ./cmd/nocoderest-lite
cp config.example.json config.json   # edit endpoints and jobs
./nocoderest-lite keys create --name ci --project tools --scopes events.read,jobs.run
./nocoderest-lite -config config.json
```

It listens on `127.0.0.1:3000` by default. TLS is terminated in front
(provider Auto-TLS proxy, Caddy, or Cloudflare); the app speaks plain
HTTP on the internal port and never handles certificates.

Try it:

```bash
curl -X POST localhost:3000/hooks/github \
  -H 'Idempotency-Key: demo-1' -d '{"hello":"world"}'
curl localhost:3000/api/v1/events -H 'X-API-Key: <your key>'
curl localhost:3000/healthz
```

## On a VPS

Build elsewhere, ship the binary (never build on the small box):

```bash
GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" \
  -o nocoderest-lite ./cmd/nocoderest-lite
```

Copy the binary, `config.json`, and
[deploy/nocoderest-lite.service](deploy/nocoderest-lite.service) to the
server, enable the systemd unit, point your subdomain's reverse proxy at
port 3000. Moving provider = copy binary + DB file + config, start.

## Decisions worth knowing

- **Go, stdlib-first.** The one dependency is `modernc.org/sqlite`, a
  pure-Go SQLite driver: it keeps the single static binary and
  cross-compilation story (no CGO, no libc surprises on Alpine/Debian).
  Tradeoff: larger binary and slower first build than `mattn/go-sqlite3`.
- **SQLite file, WAL mode.** Binary + DB file + config is the whole
  platform. Postgres is the documented exit if multi-writer ever arrives.
- **Config is JSON** (chosen over TOML/YAML: stdlib parses it, no new
  dependency; definitions stay plain files in git).
- **Handlers:** built-in `log` and `http_callback` first; plugins only
  if demanded.
- **Idle until something arrives:** workers park, cron is a timer,
  near-zero idle CPU.

## Test

```bash
go vet ./...
go test ./...
```
