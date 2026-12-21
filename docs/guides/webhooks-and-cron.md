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

**Start from** fills the form for common senders (GitHub releases, pushes and
failed workflows; Telegram) and shows what to do on their side. **Act only
when** takes a field of what arrives, such as `action` = `published`; other
deliveries are recorded and skipped. **Last delivery** shows what arrived.

## Cron jobs

Choose every few minutes, daily, weekly or monthly, or write cron: minute,
hour, day, month, weekday. Each job has a time zone (new ones take the one in
Settings), and the form shows the next runs before you save.

## What to do with an event

- **Send a server status report** (cron jobs): disk, memory, database, events
  run and failed, traffic and the last backup, over a day, week or month. It
  goes to Telegram and shows under the event.
- **Check a page** (cron jobs): open an address and fail if it errors, lacks
  some text or is too slow. Telegram hears when it fails and when it recovers.
- **Record it.**
- **Send it on** to an address of yours. It can arrive more than once: use the
  `Idempotency-Key` header. Make a **signing secret** on the project's Keys tab
  and each one carries `X-Sethu-Signature`, `sha256=` and the HMAC of the body.
- **Tell me on Telegram.** A message of your own can use placeholders:
  `{date}`, `{time}`, `{weekday}`, `{project}`, `{name}`, `{disk_free}`,
  `{disk_used}`, `{disk_percent}`, `{memory_used}`, `{memory_free}`,
  `{uptime}`, `{events_done}`, `{events_failed}`, and from a webhook
  `{payload}` or any field, such as `{payload.repository.name}`. **Preview**
  shows the result before you save.
