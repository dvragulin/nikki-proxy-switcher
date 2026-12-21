# Nikki Proxy Switcher

Browse a Clash/Mihomo subscription, test proxies from your computer, and replace
one named proxy in an [OpenWrt Nikki](https://github.com/nikkinikki-org/OpenWrt-nikki)
profile over SSH. Browsing and latency tests work without a router or VPN client.

## Install

Download the archive for your computer and `SHA256SUMS` from
[GitHub Releases](https://github.com/dvragulin/nikki-proxy-switcher/releases).

| `uname -sm` | Archive suffix |
| --- | --- |
| `Darwin arm64` | `darwin-arm64.tar.gz` |
| `Darwin x86_64` | `darwin-amd64.tar.gz` |
| `Linux x86_64` | `linux-amd64.tar.gz` |
| `Linux aarch64` | `linux-arm64.tar.gz` |

In the download directory, set `archive` to the filename you downloaded.
This example uses macOS on Apple silicon.

```sh
archive=nikki-proxy-switcher-v1.0.1-darwin-arm64.tar.gz
grep -F "  $archive" SHA256SUMS | shasum -a 256 -c -
```

On Linux, use `sha256sum -c -` if `shasum` is unavailable. Continue only if the
checksum reports `OK`.

```sh
tar -xzf "$archive"
mkdir -p "$HOME/.local/bin"
install -m 755 "${archive%.tar.gz}/nikki-proxy-switcher" "$HOME/.local/bin/"
export PATH="$HOME/.local/bin:$PATH"
nikki-proxy-switcher version
```

Add the `export` line to your shell profile for future sessions. Release binaries
are unsigned.

### Build from source

Building from source requires Go 1.26 or later, Git, and Make.

```sh
git clone https://github.com/dvragulin/nikki-proxy-switcher.git
cd nikki-proxy-switcher
make build
export PATH="$PWD/bin:$PATH"
```

## First run

Run `nikki-proxy-switcher init` to create `~/.config/nikki-proxy-switcher/config.yaml`
with owner-only permissions. If the file exists, edit it directly.
Use `--config ~/path/to/config.yaml` to select a different file.

In `config.yaml`, use the placeholder below or set `subscription.url` to the
HTTPS link from your provider. See the [example configuration](examples/config.example.yaml)
for all default settings.

```yaml
subscription:
  url: "${NIKKI_SWITCHER_SUB_URL}"
```

A nonempty `NIKKI_SWITCHER_SUB_URL` takes precedence over the URL in the file.
To set it for this session without saving the link in shell history, paste the
URL at the prompt in Bash or Zsh.

```sh
printf 'Subscription URL: ' && IFS= read -rs NIKKI_SWITCHER_SUB_URL &&
  export NIKKI_SWITCHER_SUB_URL && printf '\n'
```

The provider receives your device ID. On macOS, keep `subscription.device.hwid`
at `auto`. On Linux, enter the registered ID (10–64 ASCII letters, digits,
`=` or `-`) and set `subscription.device.os` to match the device.

Start `nikki-proxy-switcher` and **press r to download the catalog**.
Press **t** to test the selected proxy. Later launches use the last valid download.

| Key | Action |
| --- | --- |
| ↑ / ↓ or k / j | Move through the list |
| / then Enter | Filter by name, address, or type |
| s | Sort by latency or name |
| r | Refresh in subscription order and keep the filter |
| t / T | Test the selected proxy or all proxies |
| u | Refresh router status |
| Enter | Review a proxy change |
| b then Enter | Choose a backup to restore |
| y / Esc | Confirm or cancel |
| ? / q | Show help or quit |

### Command line

Use an exact proxy name from `list` in place of `Finland 01`.

```sh
nikki-proxy-switcher fetch
nikki-proxy-switcher list
nikki-proxy-switcher test "Finland 01"
nikki-proxy-switcher test --all
```

Both `fetch` and **r** update the cache. `fetch` also saves the original YAML
to `subscription-YYYYMMDD-HHMMSS.yaml` in the current directory. Use
`fetch --output ~/Downloads/subscription.yaml` to choose a new file.
**The export and cache contain credentials.** Existing exports are never overwritten.

## Connect to Nikki

Leave `router.host` empty for local testing. To switch proxies over SSH, the
router account needs permission to replace the profile, write backups, and
restart Nikki.

1. In LuCI, select a file-based profile. Find the entry you want to replace
   under `proxies`. Its name must occur exactly once.
2. Verify the router's SSH host key and set up key-based login. Check access
   with `ssh -o BatchMode=yes root@192.168.1.1 /etc/init.d/nikki status`,
   using your router's address.
3. Edit the existing `router` and `nikki` sections in `config.yaml`.
   Use the name from the router profile for `proxy_name`.

```yaml
router:
  host: "192.168.1.1"
  user: root
  identity_file: "~/.ssh/id_ed25519"
nikki:
  config_path: /etc/nikki/profiles/custom.yaml
  proxy_name: PROXY
  run_dir: /etc/nikki/run
```

Leave `identity_file` empty for OpenSSH to choose the key. Use `~/` for local
paths and absolute paths on the router. Match `run_dir` to Nikki's Mihomo `-d`
directory so validation can find rules and geodata.

### Preview a change

```sh
nikki-proxy-switcher status
nikki-proxy-switcher backups
nikki-proxy-switcher apply "Finland 01" --dry-run
```

These commands only read from the router. A dot marks proxies that match the
current connection settings. The dry run checks the proposed YAML locally.
The router runs Mihomo validation during an actual update if Mihomo is available.

### Apply or restore

**The CLI can replace the profile and restart Nikki immediately.** The terminal
interface asks you to confirm with **y**.

| Command | Effect |
| --- | --- |
| `nikki-proxy-switcher apply "Finland 01"` | Replace the proxy entry, keeping its name. Identical settings skip the restart. |
| `nikki-proxy-switcher rollback` | Restore the newest backup that differs from the current profile. |
| `nikki-proxy-switcher rollback "filename-from-backups"` | Restore a specific backup by filename. |

Rollback restores the **entire profile**. By default, the router keeps ten
backups per profile. If a second SSH connection fails to confirm the change
within 60 seconds, the router attempts to restore the previous file and restart
Nikki. A reboot interrupts this safeguard. The router needs `sha256sum`,
`timeout`, `nohup`, and `setsid`.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| `catalog unavailable` | Press **r**. Check the URL, device ID, and device limit if the download fails. |
| Subscription rejected | Use a direct HTTPS link with one token in the path. The YAML must include proxy groups and at least one valid VLESS proxy. |
| SSH fails | Check the host key, port, user, and key path. Use `~/` because YAML paths do not expand `$HOME`. |
| Managed proxy missing | Check `nikki.config_path` and the exact proxy name in that file. |
| Mihomo rejected the profile | Check `nikki.run_dir`, file permissions, rule providers, and geodata on the router. |
| Tests time out | Check `healthcheck.url`, `healthcheck.timeout` (5s), and `healthcheck.concurrency` (8). |

[Architecture and storage](https://github.com/dvragulin/nikki-proxy-switcher/blob/master/docs/architecture.md) ·
[Testing and releases](https://github.com/dvragulin/nikki-proxy-switcher/blob/master/docs/roadmap.md) ·
[GPL v3.0](LICENSE)
