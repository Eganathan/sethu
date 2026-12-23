# Sethu

A small backend you run yourself. One program and one SQLite file give each of
your projects:

- **Tables with a REST API:** declare fields, publish a version, call it.
- **A JSON store** with optional expiry.
- **Webhooks and cron jobs:** recorded, retried, replayable.
- **Telegram messages**, including alerts when something fails.
- **Artifacts** you add when wanted: announcements to a channel, a sign-in code, and Smriti, a memory your AI agents share, kept in your own private GitHub repository.
- **A web UI** to set all of it up.

**[sethu.eknath.dev](https://sethu.eknath.dev/)**: what it does and the
[guide](https://sethu.eknath.dev/guides/).

It is built for a small server: about 15 MB of memory when idle, no database
server, nothing else to run. One owner per installation.

> **Status:** in development. There is no stable release yet.

## Install

On a Linux server, as root:

```bash
curl -fsSL https://raw.githubusercontent.com/Eganathan/sethu/master/deploy/install.sh | bash
```

This needs a published [release](https://github.com/Eganathan/sethu/releases).
Then follow the [guide](https://sethu.eknath.dev/guides/).

## Run from source

Needs Go 1.26 and Node 22 or later.

```bash
make ui                                             # build the UI
go build -tags embedui -o sethu ./cmd/sethu
./sethu                                             # http://127.0.0.1:3000
```

On first start the owner key is written to `owner.key`. Sign in with it.

## Configuration

Everything is set up in the UI. A JSON file (`-config`) or these variables
change how the server starts:

| Variable | Meaning | Default |
|---|---|---|
| `SETHU_ADDR` | where to listen | `127.0.0.1:3000` |
| `SETHU_DB` | the database file; other data sits beside it | `sethu.db` |
| `SETHU_WORKERS` | events handled at once | `2` |
| `SETHU_UI_DIR` | serve the UI from a folder instead | built in |

Sethu speaks plain HTTP. Put HTTPS in front of it: your provider's proxy,
Caddy or Cloudflare.

## Restore

```bash
sethu restore --file sethu-backup.tar.gz --dir /opt/sethu   # with Sethu stopped
```

## Develop

```bash
make test    # unit tests
make e2e     # every screen in a headless Chrome
```

## Guides

[Install](docs/guides/install.md) ·
[First steps](docs/guides/first-steps.md) ·
[Tables](docs/guides/tables.md) ·
[Store](docs/guides/store.md) ·
[Webhooks and cron](docs/guides/webhooks-and-cron.md) ·
[Telegram](docs/guides/telegram.md) ·
[Artifacts](docs/guides/artifacts.md) ·
[Sign-in](docs/guides/sign-in.md) ·
[Backups and security](docs/guides/backup-and-security.md) ·
[API](docs/API.md)

## Licence

[MIT](LICENSE)
