# Nikki Proxy Switcher

Download a LastDep subscription, measure proxy latency from your computer, and
switch one named proxy in an existing [Nikki](https://github.com/nikkinikki-org/OpenWrt-nikki)
profile on OpenWrt. Use the terminal interface or run individual commands.

You can browse and test proxies without a router. The app embeds Mihomo for
local checks. It does not create a TUN interface, open a local proxy port, or
change your computer's network settings.

[Install](#install) · [First run](#first-run) · [Connect to Nikki](#connect-to-nikki) · [Releases](#releases)

## Install

Download the archive for the **computer running the app** and `SHA256SUMS`
from [GitHub Releases](https://github.com/dvragulin/nikki-proxy-switcher/releases).
Use `uname -sm` to identify your platform.

| Computer | Archive suffix |
| --- | --- |
| macOS, Apple silicon | `darwin-arm64.tar.gz` |
| macOS, Intel | `darwin-amd64.tar.gz` |
| Linux, x86-64 | `linux-amd64.tar.gz` |
| Linux, ARM64 | `linux-arm64.tar.gz` |

For example, on an Apple silicon Mac, run the following in the download
directory. Replace the version with the release you downloaded.

```sh
archive=nikki-proxy-switcher-v1.0.1-darwin-arm64.tar.gz
grep -F "  $archive" SHA256SUMS | shasum -a 256 -c -
```

Check for `OK` before extracting. On Linux you can use `sha256sum -c -`
instead of `shasum -a 256 -c -`.

```sh
tar -xzf "$archive"
mkdir -p "$HOME/.local/bin"
install -m 755 "${archive%.tar.gz}/nikki-proxy-switcher" "$HOME/.local/bin/"
export PATH="$HOME/.local/bin:$PATH"
nikki-proxy-switcher version
```

Add the `export` line to your shell profile to keep the command available
in new terminals. The release binaries are unsigned. If your system requires
a trusted signature, use the source build below.

### Build from source

With Go 1.26 or later, Git, and Make installed, run these commands from a terminal.
If you already have the repository, start with `make build` in its root.

```sh
git clone https://github.com/dvragulin/nikki-proxy-switcher.git
cd nikki-proxy-switcher
make build
export PATH="$PWD/bin:$PATH"
nikki-proxy-switcher version
```

## First run

1. Run `nikki-proxy-switcher init`. This creates
   `~/.config/nikki-proxy-switcher/config` with owner-only permissions.
   If the file exists, open it directly. The command never overwrites it.
2. Open that file in a text editor. Set `subscription.url` to your personal
   LastDep HTTPS link. Keep the token out of shell history, screenshots, and Git.
3. On macOS, leave `subscription.device.hwid` set to `auto`. On Linux,
   enter the registered device ID supplied for your subscription. The ID
   accepts 10–64 letters, digits, `=` or `-`. Set `device.os` to match the
   device. The default user agent requests a Clash/Mihomo profile.
4. Leave `router.host` empty until you want to use SSH.

The minimum configuration on macOS looks like this. Replace the placeholder
with your actual link. See the [complete example](examples/config.example.yaml)
for the remaining defaults.

```yaml
subscription:
  url: "https://sub.lastdep.net/REPLACE_WITH_YOUR_TOKEN"
  device:
    hwid: auto
```

Run `nikki-proxy-switcher` and press **r** to download the subscription.
The first launch starts with an empty catalog. Once the rows appear, press
**t** to check the selected server or **T** to check all servers. Measurements
reflect connectivity from this computer. The router may see different results.

For a command-line workflow, use the exact proxy name printed by `list`.

```sh
nikki-proxy-switcher fetch
nikki-proxy-switcher list
nikki-proxy-switcher test "Finland 01"
nikki-proxy-switcher test --all
```

`fetch` updates the cache and writes the original YAML to
`lastdep-YYYYMMDD-HHMMSS.yaml` in the current directory. Use
`fetch --output ~/Downloads/subscription.yaml` for another destination.
Existing exports are preserved. Pressing **r** in the terminal interface
updates only the cache. A failed download leaves the last valid catalog available.

### Keyboard shortcuts

| Key | Action |
| --- | --- |
| ↑ / ↓ or k / j | Move through the list |
| / then Enter | Filter by name, address, or type |
| s | Toggle sorting by latency or name |
| r | Refresh and restore LastDep order, keeping the search filter |
| t / T | Test the selected proxy or all proxies |
| u | Read the router and service status |
| Enter | Review the selected change |
| b then Enter | Select a backup to restore |
| y | Confirm the pending change |
| Esc | Cancel the operation, close a dialog, or clear the search |
| ? / q | Show help or quit |

## Connect to Nikki

Skip this section for local testing. The computer needs OpenSSH. The router
needs a running Nikki installation, a file-based profile, and SSH access
with permission to read and replace that profile, create backups, and restart Nikki.

1. In LuCI, select the profile you want to manage. Find the absolute path of
   that file and the name of the proxy to replace under `proxies`. The name
   must occur exactly once. Use the name of the individual proxy entry.
2. Verify the router's SSH host key and configure key-based login or SSH Agent.
   Check that a non-interactive connection works, for example with
   `ssh -o BatchMode=yes root@192.168.1.1 /etc/init.d/nikki status`.
3. Edit the existing `router` and `nikki` sections of the app configuration.
   Replace these sample values with your own.

```yaml
router:
  host: "192.168.1.1"
  port: 22
  user: root
  identity_file: "~/.ssh/id_ed25519"
  timeout: 10s
nikki:
  config_path: /etc/nikki/profiles/custom.yaml
  proxy_name: PROXY
  run_dir: /etc/nikki/run
  restart_command: /etc/init.d/nikki restart
  backup:
    directory: /etc/nikki/backups/nikki-proxy-switcher
    retention: 10
  rollback:
    enabled: true
    timeout: 60s
```

Use `~/` for local paths. Literal `$HOME` in YAML is not expanded.
An empty `identity_file` lets OpenSSH select the key. Remote paths must be
absolute. Set `nikki.run_dir` to the directory passed to Mihomo with `-d`
by the Nikki service. This is where Mihomo resolves relative rules and geodata.

### Check before applying

These commands read the current profile and backups without changing the router.

```sh
nikki-proxy-switcher status
nikki-proxy-switcher backups
nikki-proxy-switcher apply "Finland 01" --dry-run
```

The app compares connection settings while ignoring the proxy name.
A dot marks matching rows. Multiple matches are reported together.
Dry-run checks the proposed YAML locally. The router's Mihomo validation
runs during the actual update.

### Apply or restore

**These commands can replace the router profile and restart Nikki immediately.**
The terminal interface asks for confirmation. The CLI treats the command itself
as confirmation.

```sh
nikki-proxy-switcher apply "Finland 01"
nikki-proxy-switcher rollback
nikki-proxy-switcher rollback "filename-from-backups"
```

Applying replaces the entire proxy entry and keeps its configured name.
An identical proxy requires no restart. The app leaves profile selection,
routing rules, DNS, and firewall management to Nikki.

A backup contains the **whole original profile**. Without a filename, rollback
restores the latest different backup. By default, the router retains ten copies
per profile. With automatic rollback enabled, a detached process on the router
waits up to 60 seconds for confirmation over a second SSH connection. If the
connection is lost, it attempts to restore the previous file and restart Nikki.
Allow enough time for the restart and reconnection. A router reboot interrupts
this safeguard. The router needs `sha256sum`, `timeout`, `nohup`, and `setsid`.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| `catalog unavailable` or `not downloaded` | Press **r** or run `fetch`. Verify the subscription URL and registered HWID. |
| Subscription rejected | Use the original HTTPS URL on `sub.lastdep.net`. Check the device limit. Redirects and placeholder profiles are rejected. |
| SSH unavailable | Check the host, port, user, known host key, and private key path. |
| Managed proxy missing | Check the selected file in LuCI and the exact `nikki.proxy_name`. |
| Mihomo blocked a path | Compare `nikki.run_dir` with the service's `-d` directory and check file-backed rules. |
| A proxy times out | Check `healthcheck.url`, `timeout`, and `concurrency`. Defaults are Google's generate_204 endpoint, 5 seconds, and 8 workers. |

Use `--config ~/path/to/config` with any command to choose another configuration.
The default cache is `~/.cache/nikki-proxy-switcher/`. It contains credentials
in `subscriptions/lastdep.yaml` and test results in `healthchecks.json`.
Update metadata lives in `~/.local/share/nikki-proxy-switcher/state.yaml`.
Use separate storage directories for different subscriptions.

## Releases

Run `make check` for local checks. Run `make package VERSION=v1.0.1` to build
all four archives and `SHA256SUMS` under `dist/packages/v1.0.1/` without publishing.

The [GitHub Actions workflow](https://github.com/dvragulin/nikki-proxy-switcher/actions/workflows/ci.yml) runs `go vet` and
`go test` on pull requests, pushes to `main` or `master`, and stable version tags.
To publish, commit the project including `.github/workflows/ci.yml` and push
the branch to GitHub. Enable Actions and allow the release job to write repository
contents. From the commit you want to release, push an unused version tag.
The built-in `GITHUB_TOKEN` is sufficient.

```sh
git tag v1.0.1
git push origin v1.0.1
```

After the tests pass, Actions builds the archives, checks their SHA-256 sums,
and creates the GitHub Release using the repository token. The tag supplies
the version printed by the binary. The workflow does not replace existing releases.

## License

[GNU General Public License v3.0](LICENSE). See the [architecture](https://github.com/dvragulin/nikki-proxy-switcher/blob/master/docs/architecture.md)
and [development notes](https://github.com/dvragulin/nikki-proxy-switcher/blob/master/docs/roadmap.md) in Russian for implementation details.
