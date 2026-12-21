# POSIX sh on OpenWrt. The profile is passed as raw stdin, never as shell text.
set -eu
umask 077
action=$1 file=$2 dir=$3 prefix=$4 id=$5 original=$6 candidate=$7 keep=$8 delay=$9
shift 9
watch=$1 run_dir=$2
shift 2
lock="$file.nps-lock"
pending="$lock/$id"
stage="$lock/new"
backup="$dir/$id"
digest() { sha256sum < "$1" | cut -d ' ' -f1; }
finish() {
    # Never disarm a watchdog belonging to another transaction.
    [ "$(digest "$file")" = "$candidate" ] || exit 46
    rmdir "$pending" || exit 46
    trap 'rmdir "$lock" || exit 46' EXIT
    # Match only this profile's own backup namespace, newest first.
    count=0
    for name in $(cd "$dir" && ls -1 | grep -E "^$prefix[0-9]{8}-[0-9]{6}-[0-9a-f]{16}[.]yaml$" | sort -r); do
        count=$((count+1))
        if [ "$count" -gt "$keep" ]; then rm -f "$dir/$name" || exit 47; fi
    done
    exit 0
}
if [ "$action" = confirm ]; then finish; fi
[ -f "$file" ] && [ ! -L "$file" ] || exit 40
mkdir "$lock" || exit 41
cleanup() { rm -f "$stage" "$lock/ready"; rmdir "$pending" "$lock" 2>/dev/null || :; }
trap cleanup EXIT
for tool in timeout sha256sum cut grep sort; do command -v "$tool" >/dev/null || exit 45; done
[ "$(digest "$file")" = "$original" ] || exit 42
mkdir -p "$dir"
[ ! -L "$dir" ] || exit 40
(set -C; cat "$file" > "$backup") || exit 43
[ "$(digest "$backup")" = "$original" ] || exit 43
cp -p "$file" "$stage"
cat > "$stage"
[ "$(digest "$stage")" = "$candidate" ] || exit 43
if command -v mihomo >/dev/null 2>&1; then
    # Use the same safe-path root and relative assets as Nikki's init script.
    [ -d "$run_dir" ] || exit 51
    if ! check=$(mihomo -d "$run_dir" -t -f "$stage" </dev/null 2>&1); then
        # The raw log may contain private endpoints, keys or profile fragments.
        case "$check" in
            *"not subpath of home directory"*|*"SAFE_PATHS"*) exit 50 ;;
            *"GeoIP"*|*"GeoSite"*|*"geodata"*|*"MMDB"*) exit 52 ;;
            *"proxy "*|*"proxy["*|*"Proxy "*|*"proxies["*) exit 53 ;;
            *"rule provider"*|*"rule-provider"*|*"rule set"*|*"RULE-SET"*) exit 54 ;;
            *"yaml:"*) exit 55 ;;
            *) exit 44 ;;
        esac
    fi
    unset check
fi
[ "$(digest "$file")" = "$original" ] || exit 42
mkdir "$pending"
if [ "$delay" -gt 0 ]; then
    nohup setsid sh -c "$watch" watch "$delay" "$file" "$backup" "$id" "$original" "$candidate" "$@" </dev/null >/dev/null 2>&1 &
    tries=0
    while [ ! -f "$lock/ready" ]; do
        tries=$((tries+1))
        [ "$tries" -le 3 ] || exit 45
        sleep 1
    done
    rm -f "$lock/ready"
fi
[ "$(digest "$file")" = "$original" ] || exit 42
[ -d "$pending" ] || exit 46
# A disconnect must not disarm the watchdog once the new profile is visible.
trap - EXIT
if ! mv -f "$stage" "$file"; then cleanup; exit 43; fi
if timeout 30 "$@" </dev/null >/dev/null 2>&1 && sleep 1 &&
   timeout 5 "$1" status 2>/dev/null | grep -q '^running'; then
    if [ "$delay" -eq 0 ]; then finish; fi
    [ -d "$pending" ] || exit 46
    exit 0
fi
# Immediate recovery on a failed restart, even if delayed recovery is disabled.
sh -c "$watch" recover 0 "$file" "$backup" "$id" "$original" "$candidate" "$@" || exit 49
exit 48
