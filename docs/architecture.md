# Architecture

The Cobra CLI and Bubble Tea interface call the same operations in
[internal/app](../internal/app). Running the binary without arguments opens
the proxy list. Closing it stops local checks. A rollback timer already
running on the router continues independently.

## Subscription download

[config](../internal/config) loads one YAML document over the defaults used by
`init` and rejects unknown fields. Only `subscription.url` supports the
`${NIKKI_SWITCHER_SUB_URL}` placeholder. A nonempty environment value takes
precedence. The app removes this variable from the environment of `ssh` and `ioreg`.

On macOS, `hwid: auto` reads `IOPlatformUUID` with `ioreg` and hashes its
case-sensitive value with SHA-256. The first 16 hexadecimal digits, uppercased,
form the device ID sent to the provider. This follows the
[FlClashX device ID algorithm](https://github.com/flclashx/FlClashX/blob/v0.5.12/lib/common/device_identity.dart).

[subscription](../internal/subscription) requests an HTTPS URL with a single
token in the path. It rejects redirects and limits the decompressed response
to 8 MiB. The profile must contain `proxies` and `proxy-groups`, unique proxy
names, and at least one VLESS entry with a valid server, port, and UUID.
Placeholder profiles fail validation. Connectivity tests run separately.

## Local files

| Default path | Contents |
| --- | --- |
| `~/.config/nikki-proxy-switcher/config.yaml` | Application settings |
| `~/.cache/nikki-proxy-switcher/subscriptions/current.yaml` | Last validated response, including credentials |
| `~/.cache/nikki-proxy-switcher/healthchecks.json` | Latency results |
| `~/.local/share/nikki-proxy-switcher/state.yaml` | Subscription update metadata |

Set distinct `storage.cache_dir` and `storage.data_dir` values when switching
between subscriptions. Changing `--config` alone leaves both paths unchanged.

[storage](../internal/storage) creates directories with mode `0700` and files
with mode `0600`. It writes and syncs a temporary file beside the destination.
New configs and exports use a hard link to prevent overwrites. Cache and state
updates use atomic renames per file. An export can survive a failed cache update.

## Proxy matching and latency

[proxy](../internal/proxy) fingerprints each proxy with SHA-256 over JSON with
sorted keys. It excludes the top-level `name` and retains nested names and array
order. Subscription updates match entries by name, then compare fingerprints.
Router matching uses only the fingerprint, so several rows can match.

[healthcheck](../internal/healthcheck) creates a [Mihomo adapter](https://github.com/MetaCubeX/mihomo/blob/v1.19.35/adapter/parser.go)
per proxy, calls `URLTest`, then closes the adapter. Tests run on the local
computer without opening a listening port or changing system proxy settings.
They support `vless`, `vmess`, `ss`, `ssr`, `trojan`, `socks5`, `http`, `hysteria2`,
`tuic`, and `anytls`. Chains, external keys, plugins, and interface binding
are unsupported.

By default, eight workers test `https://www.gstatic.com/generate_204`.
The five-second timeout starts when a worker picks up a proxy. Mihomo's
`unified-delay` setting applies to the whole process, so batches run one at
a time. With the setting enabled, Mihomo sends a second HEAD request.
Cached results depend on the name, fingerprint, test settings, and
`unified-delay`. Cancellation preserves completed results.

## Profile changes and recovery

[router](../internal/router) uses OpenSSH with strict host key checking,
batch mode, and forwarding disabled. The profile travels over standard input.
[nikki](../internal/nikki) replaces one YAML node, keeps its name, and parses
the result again. Missing, duplicate, or anchored target entries stop the
operation. YAML formatting may change. A dry run ends before upload.

The [update script](../internal/nikki/transaction.sh) runs on the router.

1. Acquire `<profile>.nps-lock` and compare the profile's SHA-256 checksum
   with the copy read over SSH. Back up the entire original file.
2. Stage the replacement beside the profile and verify its checksum. If
   available, run `mihomo -d <run_dir> -t -f <staged-file>`. A validation
   failure leaves the active file in place.
3. With automatic rollback enabled, start the detached
   [watchdog](../internal/nikki/watch.sh) and wait for it to signal readiness.
   Recheck the original checksum, rename the staged file over the profile,
   restart Nikki, and check its status. A failed restart triggers recovery.
4. With automatic rollback enabled, a second SSH connection verifies the
   replacement checksum. Confirmation and timeout compete to remove the same
   pending directory. Only the process that removes it can proceed.
5. On confirmation, prune old backups for this profile. On timeout, the
   watchdog verifies the backup and checks that the active file still matches
   the replacement before restoring the original and restarting Nikki.

Manual rollback follows the same steps and backs up the current profile first.
The lock only coordinates switcher instances. Avoid editing the file during an
update. If recovery fails, inspect the service, profile, and backups before
removing a leftover lock.
