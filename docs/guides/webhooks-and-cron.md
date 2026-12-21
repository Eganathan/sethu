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

Choose every few minutes, daily, weekly or monthly, or write cron: minute,
hour, day, month, weekday. Each job has a time zone (new ones take the one in
Settings), and the form shows the next runs before you save.

## What to do with an event

- **Send a server status report** (cron jobs): disk, memory, database, events
  run and failed, traffic and the last backup, over a day, week or month. It
  goes to Telegram and shows under the event.
- **Record it.**
- **Send it on** to an address of yours. It can arrive more than once: use the
  `Idempotency-Key` header.
- **Tell me on Telegram**, with a message of your own.
