#!/bin/sh
# Run from the checkout root. A test-only Git shim substitutes local objects
# for the canonical HTTPS fetch. Everything else uses real Git, Go and RayCut.
set -eu
unset RAYCUT_ROOT CDPATH
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
src=$tmp/source
git clone -q --no-hardlinks . "$src"
export HOME="$tmp/home with spaces"
mkdir -p "$HOME" "$tmp/shims"
gitbin=$(command -v git)
cat > "$tmp/shims/git" <<SHIM
#!/bin/sh
set -eu
case " \$* " in
 *" fetch "*)
    [ "\${GIT_CONFIG_GLOBAL-}" = /dev/null ]
    [ "\${GIT_ALLOW_PROTOCOL-}" = https ]
    case " \$* " in
      *" fetch -q --no-tags --depth=1 https://github.com/apv022/raycut.git HEAD ") ;;
      *) exit 99 ;;
    esac
    if [ -e '$tmp/offline' ]; then exit 128; fi
    if [ -e '$tmp/interrupt' ]; then kill -TERM "\$PPID"; exit 143; fi
    export GIT_ALLOW_PROTOCOL=file
    exec '$gitbin' fetch -q --depth=1 --no-tags '$src' HEAD ;;
esac
exec '$gitbin' "\$@"
SHIM
chmod +x "$tmp/shims/git"
commit() {
    git -C "$src" add app.go update.go install.sh
    git -C "$src" -c user.name=fixture -c user.email=test@example.invalid commit -qm fixture --allow-empty
    git -C "$src" rev-parse HEAD
}
old=$(git -C "$src" rev-parse HEAD)
(cd "$src" && CGO_ENABLED=0 go build -trimpath -o "$tmp/plain" .)
export PATH="$tmp/shims:$PATH"
target=$HOME/.local/bin/raycut
cd "$tmp"
# Poison the Git config and Go flags that an unsafe implementation might use.
printf '[url "file:///invalid/"]\n insteadOf = https://github.com/\n' > "$HOME/.gitconfig"
export GOFLAGS=-invalid
curl -fsSL "file://$src/install.sh" | sh
[ "$("$target" --version)" = "raycut $old" ]
"$target" create Study >/dev/null
project=$HOME/Projects/RayCut/Study
cp "$src"/example/media/*.wav "$project/original.wav"
"$target" "$project" import "$project/original.wav" >/dev/null
snapshot() { find "$HOME/Projects" -type f -exec sha256sum {} + | sort; sha256sum "$HOME/.gitconfig"; }
snapshot > baseline
original=$(sha256sum "$target")
unchanged() {
    [ "$(sha256sum "$target")" = "$original" ]
    snapshot | cmp - baseline
    [ -z "$(find "$HOME/.local/bin" -name '.raycut.*')" ]
}
reject() {
    if "$@" >log 2>&1; then echo "unexpected success: $*"; exit 1; fi
    cat log
    unchanged
}
"$target" update | grep -F 'Already current.'
unchanged
reject sh "$src/install.sh"
mv "$target" "$tmp/managed"
cp "$tmp/plain" "$target"
original=$(sha256sum "$target")
reject "$target" update
reject sh "$src/install.sh"
mv "$tmp/managed" "$target"
original=$(sha256sum "$target")
cp "$target" "$tmp/unmanaged"
reject "$tmp/unmanaged" update
reject "$target" update --ref main
ln "$target" "$tmp/linked"
reject "$target" update
unlink "$tmp/linked"
new=$(commit)
"$target" update --check > log
grep -F "Installed commit: $old" log
grep -F "Fetched commit: $new" log
unchanged
touch offline
reject "$target" update
unlink offline
touch interrupt
reject "$target" update
unlink interrupt
"$target" update
[ "$("$target" --version)" = "raycut $new" ]
original=$(sha256sum "$target")
unchanged
printf '\nintentional build failure\n' >> "$src/app.go"
bad=$(commit)
reject "$target" update
grep -F "Fetched commit: $bad" log
grep -F 'source build failed' log
"$target" "$project" inspect >/dev/null
unchanged
echo 'PASS: piped install, current, check, update, offline, interrupt, failed build, unsupported paths and preserved data'
