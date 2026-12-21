# Telegram messages and failure alerts

1. In Telegram, message **@BotFather**, send `/newbot`, and copy the token.
2. Send your new bot any message.
3. Find your chat number: open
   `https://api.telegram.org/botTOKEN/getUpdates` (with your token) and read
   `chat.id`.
4. In **Settings**, save the token and chat, then **Send a test message**.

You are then told when a webhook, job or scheduled backup gives up, at most
once an hour for each. The message never includes what was received.

## One bot, many places

Every message starts with labels, such as `#blog #failure`. A project can name
its own chat under **Edit**. For one thread per project, make a group, turn on
**Topics**, add the bot, and use `chat:topic`: a message link
`t.me/c/1234567890/45/67` means `-1001234567890:45`.
