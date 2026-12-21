# First steps

1. **Sign in** with your owner key. It stays in that browser tab only.
2. Follow the setup checklist (later under **Settings**): it lists what a new
   server needs and ticks what is done.
3. **New project.** A project holds its own tables, store, webhooks, jobs and
   keys. Names are small letters, digits and `-`.
4. Add what you need from the project's tabs.
5. The **?** at the top right opens this guide at the page for the screen you're
   on.
6. **Health** shows memory, disk, database size, traffic and anything wrong.
7. **Settings** holds sign-in, websites, Telegram, backups, blocked addresses
   and limits.

## Keys

- Your **owner key** can do everything. Keep it out of apps. Replace it in
  Settings; if you lose it, run `sudo -u sethu sethu owner reset --db /opt/sethu/sethu.db`
  on the server.
- A **project key** (Keys tab) works inside one project, with only what you
  tick. Send it as `X-API-Key`. Never put it in web or mobile app code.
