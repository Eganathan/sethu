# Install on a server

You need a Linux server (1 GB of memory is plenty), root on it, and a domain
whose HTTPS is handled in front: your provider's proxy, Caddy or Cloudflare.
Sethu itself speaks plain HTTP.

## One command

```bash
curl -fsSL https://raw.githubusercontent.com/Eganathan/sethu/master/deploy/install.sh | sudo bash
```

It downloads the release for your processor, checks it, creates a `sethu`
user, installs to `/opt/sethu` and starts a systemd service.

## Then

1. Save your owner key and remove the file:
   `sudo cat /opt/sethu/owner.key && sudo rm /opt/sethu/owner.key`
2. Point your domain at port 3000. If it answers **502**, the proxy cannot
   reach `127.0.0.1`: set `"addr": "0.0.0.0:3000"` in `/opt/sethu/config.json`
   and `sudo systemctl restart sethu`.
3. Open `https://your-domain/`.

## Upgrade

Run the same command again. The data is copied to `/opt/sethu/backups/` first,
and the old version returns if the new one does not start.

## Settings at install time

| Variable | Meaning |
|---|---|
| `SETHU_VERSION` | a release tag; default is the latest |
| `SETHU_ADDR` | where a new install listens; default `127.0.0.1:3000` |
| `SETHU_DIR` | where it lives; default `/opt/sethu` |

## Look when something is wrong

```bash
systemctl status sethu
journalctl -u sethu -n 50
```
