# piv-tray

Pure-Go (`CGO_ENABLED=0`), native system tray companion for PIV smartcards built with [MyGo](https://mygo.run/).

- Watches PC/SC readers live via `pcsc.Watch` without prompting for a PIN (never touches PIN retry counters).
- Changes tray icon dynamically: gray (no card), blue/green (card inserted), amber (cert expiring soon / low PIN retries), red (cert expired / PIN blocked).
- Inspect all populated slots (`9A`–`9E`, retired `82`–`95`), copy **SSH public keys**, **certificate PEM**, or **Card UUID** in one click.
- Quick actions: **Reload `piv-ssh-agent`** (`SIGHUP` / `systemctl --user reload`) and **Lock Screen**.
- Desktop notifications for expiring or expired certificates (configurable via `warn_days`, default `30`).

## Config (`~/.config/piv-tray/config.yaml`)

```yaml
reader: "Alcor Link AK9563"
warn_days: 30
notify_expiry: true
notify_events: false
```

## Fedora / GNOME note

GNOME Shell needs the AppIndicator extension to display tray icons (KDE Plasma, Sway/Waybar, macOS, and Windows show them natively):

```sh
sudo dnf install gnome-shell-extension-appindicator
```

Enable as a `systemd --user` service:

```sh
systemctl --user enable --now piv-tray.service
```

## License

MIT — see [LICENSE](LICENSE).
