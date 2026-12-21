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

**Restore:** stop Sethu, delete `sethu.db-wal` and `sethu.db-shm`, unpack the
archive where the database is, give the files back to Sethu
(`sudo chown -R sethu:sethu /opt/sethu`), and start again.

## Security

- Every request needs a key, except the health check, the sign-in page,
  webhooks (checked their own way) and reads of public tables.
- Use HTTPS in front. Whoever handles HTTPS can see what passes, keys included.
- **Blocked addresses** and keys limited to addresses need the caller's real
  address. Behind a proxy, turn on the setting and check the address Settings
  shows is yours. If you lock yourself out, edit `blocked` in
  `definitions.json` and restart.
- A project key left in a web page is public. Use sign-in there instead.
