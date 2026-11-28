#!/bin/sh
# Installs ikeward, as root, from the releases of its GitHub repository, each of which publishes
# this script, through curl:
#
#   set -o pipefail
#   curl -fsSL --proto '=https' --tlsv1.2 \
#       https://github.com/zadykian/ikeward/releases/latest/download/install.sh | sh
#
# Without pipefail, a curl that fails pipes nothing into sh, which exits 0 having installed nothing.
#
# It downloads the binary for this machine, ikeward-OS-ARCH, from the latest release, or from
# the one IKEWARD_VERSION names (0.1.0 or later, the first release), checks it against the
# release's ikeward.sha256, runs it for its version, and only then moves it to
# /usr/local/sbin/ikeward, where its units and strongSwan run it, replacing any ikeward there: run
# again, it updates ikeward. It finds which release is the latest once, before either download, so
# that both come from one release. IKEWARD_INSTALL_DIR and IKEWARD_REPO stand in for
# /usr/local/sbin and zadykian/ikeward, for the tests. So does IKEWARD_RELEASES_URL for GitHub's
# releases, served alike, over HTTP too where it starts with http://, as CI's release job serves a
# build, and IKEWARD_PATH for the system's directories. It runs in any POSIX sh, on Linux on x86_64
# or aarch64 or on macOS on arm64. It needs curl, and sha256sum or, as on macOS, shasum.
#
# Everything is in functions that the last line calls, so that a download cut short runs nothing.

set -eu

# Root's PATH under sudo is the user's, which on a Mac puts Homebrew's files first, and the user
# may write them: root runs the system's tools alone.
PATH=${IKEWARD_PATH:-/usr/bin:/bin:/usr/sbin:/sbin}

# say prints a message of the installer's.
say() {
    printf 'install.sh: %s\n' "$*" >&2
}

# die prints a message of the installer's and exits with status 1.
die() {
    say "$*"
    exit 1
}

# platform sets binary to the name the releases give ikeward for this machine: Linux on x86_64 or
# aarch64, or macOS on arm64.
platform() {
    os=$(uname -s)
    arch=$(uname -m)
    case $os/$arch in
    Linux/x86_64 | Linux/amd64) binary=ikeward-linux-amd64 ;;
    Linux/aarch64 | Linux/arm64) binary=ikeward-linux-arm64 ;;
    Linux/*) die "ikeward is released for x86_64 and aarch64, not $arch" ;;
    Darwin/arm64) binary=ikeward-darwin-arm64 ;;
    Darwin/*) die "ikeward is released for macOS on arm64 alone, not $arch" ;;
    *) die "ikeward is released for Linux and macOS, not $os" ;;
    esac
}

# is_version succeeds where $1 is a version X.Y.Z, as a tag vX.Y.Z holds it: three numbers, none
# empty or with a leading zero.
is_version() {
    case $1 in
    *[!0-9.]* | .* | *. | *..* | *.*.*.* | 0[0-9]* | *.0[0-9]*) return 1 ;;
    *.*.*) return 0 ;;
    *) return 1 ;;
    esac
}

# release sets tag to the release to install, IKEWARD_VERSION's, or none for the latest until
# latest finds it, and where to name it in messages.
release() {
    repo=${IKEWARD_REPO:-zadykian/ikeward}
    releases=${IKEWARD_RELEASES_URL:-https://github.com/$repo/releases}
    protocols='=https'
    case ${IKEWARD_RELEASES_URL:-} in http://*) protocols='=http,https' ;; esac
    version=${IKEWARD_VERSION:-}
    tag=
    if [ -n "$version" ]; then
        # A typo stops here, not at a download that is not found.
        is_version "${version#v}" || die "IKEWARD_VERSION is not a version, X.Y.Z: $version"
        tag=v${version#v}
        case $tag in
        v0.0.*) die "ikeward $version was never released: 0.1.0 is the first" ;;
        esac
    fi
    where="the ${tag:-latest} release of ${IKEWARD_RELEASES_URL:-$repo}"
}

# fetch runs curl over HTTPS alone, TLS 1.2 or later, with the options $@, or over HTTP too from an
# IKEWARD_RELEASES_URL that starts with http://. A reply with an HTTP error fails it, rather than its page taking the place
# of a file.
fetch() {
    curl -fsS --proto "$protocols" --tlsv1.2 "$@"
}

# latest sets tag, where none is set, to the latest release's: GitHub redirects releases/latest to
# the latest release's page, releases/tag/vX.Y.Z, or to releases where there is none. The tag goes
# into the downloads' addresses, so anything but vX.Y.Z is refused.
latest() {
    [ -z "$tag" ] || return 0
    page=$(fetch -o /dev/null -w '%{redirect_url}' "$releases/latest") ||
        die "cannot find $where"
    found=${page##*/releases/tag/v}
    if [ "$found" = "$page" ] || ! is_version "$found"; then
        die "cannot find $where: GitHub redirects to '$page'"
    fi
    tag=v$found
    where="$where, $tag"
}

# download writes the file $1 of the release tag to the file $2, or to stdout for -, following
# GitHub's redirect to where it keeps the file.
download() {
    fetch -L -o "$2" "$releases/download/$tag/$1"
}

# sha256 prints the SHA-256 checksum of the file $1, by sha256sum, or by shasum where the PATH
# holds no sha256sum, as on macOS.
sha256() {
    if command -v sha256sum >/dev/null; then
        sha256sum <"$1"
    else
        shasum -a 256 <"$1"
    fi | awk '{ print $1 }'
}

# root_only dies unless the directory $1 is owned by root, who runs ikeward from it, and is
# writable by no group or other: Homebrew on an Intel Mac hands /usr/local/sbin to its admins.
root_only() {
    # -O is in dash, bash and macOS's sh, though POSIX leaves it out.
    # shellcheck disable=SC3067
    [ -O "$1" ] || die "$1 is not root's: ikeward runs as root from it"
    [ -z "$(find "$1" -prune \( -perm -020 -o -perm -002 \))" ] ||
        die "$1 is writable by its group or others: ikeward runs as root from it"
}

main() {
    platform
    release
    # ikeward goes where only root may write, and runs as root.
    [ "$(id -u)" = 0 ] || die "ikeward installs and runs as root: run install.sh as root"
    command -v curl >/dev/null || die "curl is needed to download ikeward's releases"
    command -v sha256sum >/dev/null || command -v shasum >/dev/null ||
        die "sha256sum or shasum is needed to check ikeward's checksum"

    latest
    sums=$(download ikeward.sha256 -) || die "cannot download ikeward.sha256 from $where"
    expected=$(printf '%s\n' "$sums" |
        awk -v name="$binary" '$2 == name || $2 == "*" name { print $1 }')
    [ -n "$expected" ] || die "ikeward.sha256 of $where has no checksum for $binary"

    dir=${IKEWARD_INSTALL_DIR:-/usr/local/sbin}
    (umask 022 && mkdir -p "$dir") || die "cannot create $dir"
    dir=$(CDPATH='' cd -- "$dir" && pwd)
    root_only "$dir"
    # The download goes next to ikeward, so that moving it there replaces ikeward at once, even
    # while strongSwan or the watchdog runs it, and so that it runs from where ikeward will.
    new=
    trap '[ -z "$new" ] || rm -f "$new"' EXIT
    trap 'exit 1' HUP INT TERM
    new=$(mktemp "$dir/.ikeward.XXXXXX") || die "cannot write to $dir"
    download "$binary" "$new" || die "cannot download $binary from $where"
    [ "$(sha256 "$new")" = "$expected" ] ||
        die "$binary does not match its checksum in ikeward.sha256 of $where"
    chmod 755 "$new"
    installed=$("$new" --version </dev/null) || die "the $binary downloaded does not run"
    mv -f "$new" "$dir/ikeward" || die "cannot move ikeward to $dir"
    new=
    echo "installed $installed as $dir/ikeward"
}

main
