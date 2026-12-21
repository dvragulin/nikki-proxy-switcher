set -eu
delay=$1 file=$2 backup=$3 id=$4 original=$5 candidate=$6
shift 6
lock="$file.nps-lock"
if [ "$delay" -gt 0 ]; then
    : > "$lock/ready"
    sleep "$delay"
fi
# Only one of confirmation, immediate recovery or delayed recovery can win.
rmdir "$lock/$id" || exit 1
digest() { sha256sum < "$1" | cut -d ' ' -f1; }
[ "$(digest "$backup")" = "$original" ] || exit 1
if [ "$(digest "$file")" = "$candidate" ]; then
    cp -p "$file" "$lock/restore"
    cat "$backup" > "$lock/restore"
    [ "$(digest "$lock/restore")" = "$original" ] || exit 1
    mv -f "$lock/restore" "$file"
    timeout 30 "$@" >/dev/null 2>&1
    sleep 1
    timeout 5 "$1" status 2>/dev/null | grep -q '^running'
else
    [ "$(digest "$file")" = "$original" ] || exit 1
fi
rm -f "$lock/new" "$lock/ready"
rmdir "$lock"
