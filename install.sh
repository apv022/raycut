#!/bin/sh
# RayCut Linux source installer. Self-contained for curl | sh.
# RayCut embeds this same script for manual updates.
set -eu

fail() {
    printf 'raycut: %s\n' "$*" >&2
    exit 1
}

raycut_install() {
    umask 077
    unset CDPATH
    case ":$PATH:" in *::*|*:[!/]*) fail 'use only absolute directories in PATH' ;; esac
    case ${HOME-} in /*) ;; *) fail 'HOME must be an absolute path' ;; esac
    for tool in git env id mktemp stat flock mkdir rm ln mv uname; do
        command -v "$tool" >/dev/null || fail "missing $tool on PATH"
    done
    [ "$(uname -s)" = Linux ] || fail 'Linux only'
    uid=$(id -u)
    [ "$uid" != 0 ] || fail 'run as your own user, without sudo'
    bin=$HOME/.local/bin
    target=$bin/raycut
    mode=install
    installed=none
    if [ "$#" != 0 ]; then
        # Only an installed RayCut parent may request a replacement.
        [ "$#" = 2 ] && [ "$target" -ef "/proc/$PPID/exe" ] || fail 'install.sh takes no arguments'
        case "$1" in update|check) mode=$1 ;; *) fail 'unexpected operation' ;; esac
        installed=$2
    fi
    printf 'Installed commit: %s\n' "$installed"
    if [ "$mode" != check ]; then
        for tool in go ffmpeg ffprobe; do
            command -v "$tool" >/dev/null || fail "install $tool first (Go 1.23+, FFmpeg and ffprobe)"
        done
    fi
    [ ! -L "$HOME/.local" ] && [ ! -L "$bin" ] || fail 'refusing a symlinked install directory'
    mkdir -p "$bin"
    [ "$(stat -c %u "$bin")" = "$uid" ] || fail "you must own $bin"
    # Lock the directory itself, leaving no persistent lock or state file.
    exec 9<"$bin"
    flock -n 9 || fail 'another installation is running'
    if [ "$mode" = install ]; then
        if [ -e "$target" ] || [ -L "$target" ]; then
            fail "$target already exists. Use raycut update for a managed install"
        fi
    fi

    work=$(mktemp -d "$bin/.raycut.XXXXXXXX")
    trap 'rm -rf -- "$work"' EXIT
    trap 'exit 130' HUP INT TERM
    cd "$work"
    # Ignore inherited Git config, URL rewrites, templates, credentials and hooks.
    # HEAD follows the canonical default branch without accepting a ref argument.
    clean_git() {
        env -i PATH="$PATH" HOME="$work" HTTPS_PROXY="${HTTPS_PROXY-}" https_proxy="${https_proxy-}" \
            GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_TERMINAL_PROMPT=0 \
            GIT_ALLOW_PROTOCOL=https git -c core.hooksPath=/dev/null -c http.followRedirects=false \
            -c http.lowSpeedLimit=1 -c http.lowSpeedTime=60 "$@"
    }
    clean_git init -q --template= src
    cd src
    clean_git fetch -q --no-tags --depth=1 https://github.com/apv022/raycut.git HEAD ||
        fail 'cannot fetch the default branch. Check Git and your network'
    fetched=$(clean_git rev-parse --verify 'FETCH_HEAD^{commit}')
    case "$fetched" in ''|*[!0-9a-f]*) fail 'invalid source commit' ;; esac
    [ "${#fetched}" = 40 ] || fail 'expected a full Git commit ID'
    printf 'Fetched commit: %s\n' "$fetched"
    if [ "$installed" = "$fetched" ]; then
        echo 'Already current.'
        return
    fi
    if [ "$mode" = check ]; then
        echo 'Different commit available. Run raycut update to install it.'
        return
    fi
    clean_git checkout -q --detach "$fetched"
    # No automatic toolchain, workspace, module, proxy or binary downloads.
    env -i PATH="$PATH" HOME="$HOME" GOTOOLCHAIN=local GOENV=off GOWORK=off \
        GOPROXY=off GOSUMDB=off CGO_ENABLED=0 \
        go build -buildvcs=false -trimpath -ldflags "-X main.sourceCommit=$fetched" -o "$work/raycut" . ||
        fail 'source build failed. Check Go 1.23+ and free disk space'
    [ "$("$work/raycut" --version)" = "raycut $fetched" ] || fail 'built binary failed the version check'
    if [ "$mode" = install ]; then
        ln -T "$work/raycut" "$target" || fail "cannot create $target without overwriting an existing file"
    else
        [ ! -L "$target" ] && [ "$target" -ef "/proc/$PPID/exe" ] &&
            [ "$(stat -c %u:%h "$target")" = "$uid:1" ] || fail 'installed binary changed during update'
        mv -fT "$work/raycut" "$target"
    fi
    printf 'Installed %s at %s\n' "$fetched" "$target"
}

raycut_install "$@"
