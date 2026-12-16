# AdGuard Admin theme for WireGuard Portal

This branch (`adguard-theme`) restyles the WireGuard Portal web interface to match
AdGuard Admin: sidebar navigation, the same green palette, cards, tables, badges,
and light/dark mode, plus a FourNine home page with status tiles.

Two ways to install it:

- **Full binary (recommended):** `wg-portal-aa-linux-amd64` / `-arm64`. Official v2.3.1 server plus one
  addition: a public status endpoint (`GET /api/v0/public/status`) that the home page shows to visitors who
  are not signed in. It shares totals only: service UP/DOWN (checks the real network interface), interfaces up,
  devices connected, time since restart, data through the VPN and connected devices over the last 24 hours
  (sampled every 5 minutes and saved to `public-status-history.json` next to your `config.yml`, so it survives
  restarts and upgrades; override the path with `WG_PORTAL_STATUS_HISTORY_FILE`), and the newest handshake time.
  No names, IPs or users. Switch it off with the environment variable `WG_PORTAL_PUBLIC_STATUS=false`.

  **Announcement banner:** put text in `announcement.txt` next to your `config.yml` (or point
  `WG_PORTAL_ANNOUNCEMENT_FILE` at another file). It shows within 15 seconds, no restart. Empty the file to hide it.
- **Frontend only:** the `.tar.gz`, used with `web.frontend_filepath` on the official binary. Everything
  except the public status block (which then simply stays hidden).

Based on: **v2.3.1** (`27d1648`).

## What changed

| File | Change |
|---|---|
| `frontend/src/assets/custom.scss` | Bootswatch Lux replaced by plain Bootstrap 5.3 themed with AdGuard Admin colours |
| `frontend/src/assets/aa-theme.css` | Layout shell plus restyling of the stock pages (cards, tables, buttons, badges, forms, modals) |
| `frontend/src/App.vue` | Top navbar replaced by a sidebar, header with breadcrumb, theme switch and language picker |
| `frontend/src/main.js` | Loads `aa-theme.css` |
| `frontend/src/views/HomeView.vue` | FourNine home page: status tiles, device list, app downloads |
| `frontend/src/stores/auth.js` | Logout goes to the home page |
| `internal/app/api/v0/handlers/endpoint_public_status.go` | Public status endpoint (totals only, cached 15 s) |
| `cmd/wg-portal/main.go` | Registers the public status endpoint |
| `.github/workflows/aa-theme.yml` | Builds binaries and frontend, attaches them to the release |

## Install the full binary (native install, systemd service)

```bash
systemctl cat wg-portal | grep ExecStart        # shows where your binary lives, e.g. /opt/wg-portal/wg-portal
BIN=/opt/wg-portal/wg-portal                    # use the path from the line above
wget https://github.com/westridaz/wg-portal/releases/download/<tag>/wg-portal-aa-linux-amd64
sudo cp "$BIN" "$BIN.official"                  # keep the official binary as a fallback
sudo install -m 755 wg-portal-aa-linux-amd64 "$BIN"
sudo systemctl restart wg-portal
```

The themed frontend is built into this binary. If your `config.yml` still has `web.frontend_filepath`, remove it
(or keep the folder updated), because files there override the built-in frontend.

**Back to official:** `sudo cp "$BIN.official" "$BIN" && sudo systemctl restart wg-portal`.

## Install the frontend only (official binary)

1. Download the newest `wg-portal-frontend-aa-*.tar.gz` from this repo's Releases.
2. Unpack it:

   ```bash
   sudo mkdir -p /opt/wg-portal/frontend
   sudo tar -xzf wg-portal-frontend-aa-*.tar.gz -C /opt/wg-portal/frontend
   ```

3. In your `config.yml`, under `web:`, add:

   ```yaml
   web:
     frontend_filepath: /opt/wg-portal/frontend
   ```

4. Restart: `sudo systemctl restart wg-portal` (use your service's name), then hard-refresh the browser.

**Back to the stock look:** remove the `frontend_filepath` line and restart.

## Upgrading WireGuard Portal

The files in `frontend_filepath` keep overriding the built-in frontend after a wg-portal upgrade.
Before you upgrade wg-portal, rebase this branch on the new upstream tag and build a new release
for that version, so the frontend and backend match.

```bash
git fetch upstream tag vX.Y.Z
git rebase --onto vX.Y.Z v2.3.1 adguard-theme
git tag theme-vX.Y.Z-1 && git push origin adguard-theme theme-vX.Y.Z-1
```
