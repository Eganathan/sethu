# Run your own scripts

A cron job or a webhook can run a script that is on the server.

## Add one

```bash
cat > /opt/sethu/scripts/disk <<'END'
#!/bin/sh
df -h /
END
chmod 755 /opt/sethu/scripts/disk
```

Then **Scripts** in the UI lists it. **Test** runs it and shows the output. On a
cron job or webhook, choose **Run a script**, and tick **Send what it prints to
Telegram** if you want it.

- It runs as the `sethu` user, with a bare environment: `SETHU_PROJECT`,
  `SETHU_NAME` and `SETHU_EVENT_ID`, and none of Sethu's secrets.
- From a webhook, what arrived is on standard input. Treat it as untrusted:
  never paste it into a command.
- It is stopped after a minute. A failure is not retried; replay it from
  Activity. One cut off by a restart is marked failed, not run again.
- It shares Sethu's memory limit (256 MB). One that uses too much is killed.
- Scripts are included in backups.

## Reading the system log

Sethu's user cannot read the system journal. If a script needs it, allow that
yourself: `sudo usermod -aG systemd-journal sethu && sudo systemctl restart sethu`.

## Writing scripts in the browser

Off by default. Anyone who can write a script can run any command as the
`sethu` user, so turning it on means your owner key is enough to do that. To
turn it on, add `"allow_script_editing": true` to `/opt/sethu/config.json`, give
Sethu the folder (`sudo chown sethu:sethu /opt/sethu/scripts`) and restart.
