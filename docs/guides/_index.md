# Sethu guide

Sethu is set up in the browser. This guide takes you from an empty server to
working projects, then explains each part.

## New here

1. [Install it on a server](install.md)
2. [First steps](first-steps.md): sign in, make a project, look after your keys

## Find help for a screen

| In the app | Guide |
|---|---|
| Projects | [First steps](first-steps.md) |
| A project's Tables | [Tables and their REST API](tables.md) |
| Store | [Store items that expire](store.md) |
| Webhooks, Cron jobs, Activity | [Webhooks and cron jobs](webhooks-and-cron.md) |
| Keys | [First steps](first-steps.md#keys), [API reference](../API.md) |
| Scripts | [Run your own scripts](scripts.md) |
| Connections: Telegram | [Telegram messages and failure alerts](telegram.md) |
| Artifacts | [Announcements and a sign-in code](artifacts.md) |
| Settings: sign-in and websites | [Sign-in and websites](sign-in.md) |
| Settings: API domain | [A separate API domain](api-domain.md) |
| Settings: backups and blocked addresses | [Backups and security](backup-and-security.md) |

## Something is wrong

On the server, look at the service and its last messages:

```bash
systemctl status sethu
journalctl -u sethu -n 50
```

If that doesn't explain it,
[report it on GitHub](https://github.com/Eganathan/sethu/issues). Leave out keys
and tokens.
