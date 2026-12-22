# Backups and security

## Backups

- **Download** one from Settings. It holds your data and every secret: treat it
  like a password.
- **Scheduled:** weekly or monthly to Telegram, encrypted with a passphrase of
  at least 12 characters. Keep the passphrase somewhere else too. Without one
  you get only a reminder.

```bash
SETHU_BACKUP_PASSPHRASE='...' sethu backup decrypt --in file.tar.gz.enc --out file.tar.gz
```

## Restore

On the server, as root, with the backup file copied there:

```bash
systemctl stop sethu
sethu restore --file sethu-backup.tar.gz --dir /opt/sethu
systemctl start sethu
```

For an encrypted file from Telegram, first
`read -rs SETHU_BACKUP_PASSPHRASE && export SETHU_BACKUP_PASSPHRASE`.

What was there before is moved into a `before-restore-…` folder, so you can go
back. The file is checked before anything is touched. The owner key becomes the
one from when the backup was made.

## Security

- Every request needs a key, except the health check, the sign-in page,
  webhooks (checked their own way) and reads of public tables.
- Use HTTPS in front. Whoever handles HTTPS can see what passes, keys included.
- **Blocked addresses** and keys limited to addresses need the caller's real
  address. Behind a proxy, turn on the setting and check the address Settings
  shows is yours. If you lock yourself out, edit `blocked` in
  `definitions.json` and restart.
- A project key left in a web page is public. Use sign-in there instead.

## Moving to another server

Install Sethu on the new server, at the same version or newer, then restore
your backup there. Artifacts are part of Sethu, so what you added, with its
settings, templates and last post, comes back with the data. `sethu restore`
tells you if another version made the backup.
