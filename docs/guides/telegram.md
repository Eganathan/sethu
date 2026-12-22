# Telegram messages and failure alerts

1. In Telegram, message **@BotFather**, send `/newbot`, and copy the token.
2. Send your new bot any message.
3. Find your chat number: open
   `https://api.telegram.org/botTOKEN/getUpdates` (with your token) and read
   `chat.id`.
4. Under **Connections**, **Telegram**, save the token and chat, then **Send a test message**.

You are then told when a webhook, job or scheduled backup gives up, at most
once an hour for each. The message never includes what was received.

## Commands

Under **Connections**, **Telegram**, in **Telegram commands**, send your bot any message, press
**Find my ID**, choose yourself and **Turn on**. Your server needs its public
https address for this.

| Command | Does |
|---|---|
| `/status` | disk, memory, events, traffic |
| `/failures` | what failed lately |
| `/run PROJECT JOB` | run a cron job now |
| `/pause`, `/resume PROJECT JOB` | stop or restart a job |

Only your account is answered. There is no way to run a shell command, delete
anything or see a key. A bot delivers to one address, so do not also use it for
another webhook.

## One bot, many places

Every message starts with labels, such as `#blog #failure`. A project can name
its own chat under **Edit**. For one thread per project, make a group, turn on
**Topics**, add the bot, and use `chat:topic`: a message link
`t.me/c/1234567890/45/67` means `-1001234567890:45`.

A single webhook or cron job can have its own chat too, set on its form, so
releases can go one way and everything else another.
