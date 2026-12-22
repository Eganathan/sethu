# Artifacts: announcements and a sign-in code

Artifacts are extras that stay off until you add them, under **Artifacts**.
Both use the bot token saved under **Connections**, **Telegram**.

## Announcements

Your bot posts to your Telegram channel, so Telegram looks after who is
subscribed.

1. Make a channel in Telegram, private or public, and add your bot as an admin
   that may post.
2. Under **Artifacts**, **Announcements**: for a public channel enter `@name`.
   For a private one, post any message in it and press **Find my channel**.
   An invite link will not do. Then press **Add**.
3. Write a post and press **Post**.

**Find my channel** works only while Telegram commands are off; turn them on
again afterwards.

For an agent or a script, make a key under **Settings**, **Sethu keys**, that
may **Post announcements**:

```sh
curl -X POST https://your-server/api/v1/announce \
  -H "X-API-Key: $SETHU_KEY" -H "Content-Type: application/json" \
  -d '{"text": "Version 1.2 is out."}'
```

Sethu keeps only the last post you sent; earlier ones leave no words behind.
Wording you use often can be saved as a template (up to 20): write it, name it
and **Save as template**.

A post is up to 3500 characters. There are at most 20 a day (UTC), and the same
text is refused for 24 hours, so a caller that retries does not post twice.
Anyone holding such a key can post to your channel: give it only where needed.

**Remove** (the bin icon) deletes the channel, your templates and the last post from the
server. Messages already in Telegram stay, and so do older backups.

## Sign-in code

With this on, the owner key alone opens nothing: your bot sends a 6-digit code
to your own chat, and the code gives a session that lasts 12 hours.

1. Under **Connections**, **Telegram**, save your own chat number (a group or
   channel will not do).
2. Under **Artifacts**, **Sign-in code**, press **Send me a code** and enter it.

Scripts that used the owner key stop working; give them project keys. The chat
is fixed when you turn it on: to move it, turn it off and on again.

**If Telegram cannot be reached,** run `sethu owner reset` on the server, with
`--db` naming your database. It makes a new owner key and turns the code off.
