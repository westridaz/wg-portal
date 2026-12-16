# AdGuard Admin theme for WireGuard Portal

This branch (`adguard-theme`) restyles the WireGuard Portal web interface to match
AdGuard Admin: sidebar navigation, the same green palette, cards, tables, badges,
and light/dark mode. Only `frontend/` is changed; the Go backend is the official release.

Based on: **v2.3.1** (`27d1648`).

## What changed

| File | Change |
|---|---|
| `frontend/src/assets/custom.scss` | Bootswatch Lux replaced by plain Bootstrap 5.3 themed with AdGuard Admin colours |
| `frontend/src/assets/aa-theme.css` | Layout shell plus restyling of the stock pages (cards, tables, buttons, badges, forms, modals) |
| `frontend/src/App.vue` | Top navbar replaced by a sidebar, header with breadcrumb, theme switch and language picker |
| `frontend/src/main.js` | Loads `aa-theme.css` |
| `.github/workflows/aa-theme.yml` | Builds the frontend and publishes it as a release |

## Install on the server (native install, systemd service)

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
