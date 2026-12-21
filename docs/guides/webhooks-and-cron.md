# Webhooks and cron jobs

Every delivery and every run is written down first, then handled, retried if it
fails, and can be replayed from **Activity**.

## Webhooks

**New webhook** gives an address, `https://your-domain/hooks/NAME`. Choose how
the sender proves itself:

| Choice | For | What you give the sender |
|---|---|---|
| Signature | GitHub and similar | the address, and the secret |
| Secret header | Telegram | the `setWebhook` command shown |
| Secret address | senders that can do neither | the whole address; anyone who has it can use it |

The secret is shown once. **New secret** replaces it.

## Cron jobs

Five parts: minute, hour, day, month, weekday, **in UTC**. `0 9 * * *` is 09:00
every day; the form shows the next runs and has examples.

## What to do with an event

- **Record it.**
- **Send it on** to an address of yours. It can arrive more than once: use the
  `Idempotency-Key` header.
- **Tell me on Telegram**, with a message of your own.
