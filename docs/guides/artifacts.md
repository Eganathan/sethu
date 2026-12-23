# Artifacts: announcements, Smriti and a sign-in code

Artifacts are extras that stay off until you add them, under **Artifacts**.
Announcements and the sign-in code use the bot token saved under
**Connections**, **Telegram**.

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

## Smriti

What your agents should remember about you, kept as files in a **private**
GitHub repository of yours. Sethu is only the way in.

1. On GitHub, make a private repository with a README.
2. Under **Artifacts**, **Smriti**, paste its address.
3. Press **Make its token on GitHub**. The permissions are filled in: choose
   only that repository, generate it, paste it back and press **Save**. The
   token lasts a year; without Issues you answer in Sethu only.

For each agent, make a key under **Settings**, **Sethu keys**, that may read
Smriti, add to it, or both. Reading your feedback is a separate permission.

```sh
curl https://your-server/api/v1/smriti/brief -H "X-API-Key: $SETHU_KEY"

curl -X POST https://your-server/api/v1/smriti/entries \
  -H "X-API-Key: $SETHU_KEY" -H "Content-Type: application/json" \
  -d '{"kind": "preference", "text": "Keep UIs lean", "said": "keep it lean"}'
```

| Call | Does |
|---|---|
| `GET /api/v1/smriti/brief?project=` | What an agent reads first |
| `GET /api/v1/smriti/entries?kind=&q=` | Search |
| `POST /api/v1/smriti/entries` | Add: `kind` is preference, goal, todo, feedback or note |
| `PATCH /api/v1/smriti/entries/{id}` | `{"state": "done"}` closes a goal or to-do |
| `PUT /api/v1/smriti/projects/{name}` | A project's summary, up to 600 characters |

A preference an agent adds waits for your yes. Text that looks like a key or
password is refused. Notes and finished items leave the brief after 14 days
and are deleted after 90; deleting a file does not remove it from the
repository's history.

**MCP.** An app that speaks the Model Context Protocol needs only the address
and a key; it is told what the tools are and when to save. In Claude Code:

```sh
claude mcp add --transport http --scope user smriti \
  https://your-server/api/v1/smriti/mcp --header "X-API-Key: $SMRITI_KEY"
```

This writes the key into Claude Code's settings file on that machine.

**Answering from GitHub.** A preference waiting for your yes, and feedback,
also open an issue. Comment to reply. Close as **completed** to say yes (or
done), or as **not planned** to say no. Sethu picks it up the next time memory
is read. Anyone who can act as your GitHub account can answer this way. GitHub
does not notify you of issues made with your own token; the Telegram notice
carries the link. Deleting an entry closes its issue but does not erase it.

**Remove** forgets the repository and token. Your files stay on GitHub.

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
