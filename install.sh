#!/bin/sh
# Installs or updates Agent Terminal on macOS and Linux.
set -eu

fail() {
    echo "error: $1" >&2
    exit 1
}

# The script runs only after all of it has been downloaded, because the call to
# this function is the last line.
main() {
    url=${AGENT_TERMINAL_DOWNLOAD_URL:-https://github.com/rishiskhare/agent-terminal/releases/latest/download}
    dir=$HOME/AgentTerminal

    case $(uname -s) in
        Darwin) os=darwin ;;
        Linux) os=linux ;;
        *) fail "this system is not supported: $(uname -s)" ;;
    esac
    case $(uname -m) in
        arm64 | aarch64) arch=arm64 ;;
        x86_64 | amd64) arch=amd64 ;;
        *) fail "this processor is not supported: $(uname -m)" ;;
    esac
    archive=agent-terminal-$os-$arch.tar.gz

    # This folder is on the same disk as the final one, so that the program can
    # be replaced in one step, even while Chrome is using it.
    tmp=$(mktemp -d "$HOME/.agent-terminal-install.XXXXXX")
    trap 'rm -rf "$tmp"' EXIT

    echo "Downloading Agent Terminal..."
    curl -fsSL "$url/$archive" -o "$tmp/$archive" || fail "could not download $url/$archive"
    curl -fsSL "$url/SHA256SUMS" -o "$tmp/SHA256SUMS" || fail "could not download $url/SHA256SUMS"
    if command -v sha256sum >/dev/null; then sha="sha256sum"; else sha="shasum -a 256"; fi
    expected=$(awk -v name="$archive" '$2 == name { print $1 }' "$tmp/SHA256SUMS")
    actual=$($sha "$tmp/$archive" | awk '{ print $1 }')
    [ "$expected" = "$actual" ] || fail "the download is damaged. Try again."
    tar -xzf "$tmp/$archive" -C "$tmp"

    mkdir -p "$dir"
    mv -f "$tmp/agent-terminal" "$dir/agent-terminal"
    rm -rf "$dir/extension"
    mv "$tmp/extension" "$dir/extension"

    if command -v agent-browser >/dev/null; then
        agent-browser upgrade </dev/null ||
            echo "warning: could not update agent-browser. Run this yourself: agent-browser upgrade" >&2
    else
        echo "Installing agent-browser..."
        npm install -g agent-browser </dev/null ||
            echo "warning: could not install agent-browser. Install it, then run this again: https://agent-browser.dev" >&2
    fi

    "$dir/agent-terminal" install </dev/null
    cat <<EOF

First installation:
  1. Open chrome://extensions and turn on Developer mode.
  2. Click "Load unpacked" and choose $dir/extension
  3. Turn on remote debugging at chrome://inspect/#remote-debugging

Update: open chrome://extensions and click reload on Agent Terminal.
EOF
}

main
