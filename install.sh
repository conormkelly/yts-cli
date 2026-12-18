#!/bin/bash

# YTS CLI installer for Unix-like systems
set -euo pipefail

# Configuration. The default is a directory the user owns, so no sudo is
# needed; YTS_INSTALL_DIR picks another, such as /usr/local/bin.
GITHUB_REPO="conormkelly/yts-cli"
INSTALL_DIR="${YTS_INSTALL_DIR:-$HOME/.local/bin}"
INSTALL_DIR="${INSTALL_DIR%/}"

# HTTPS only, TLS 1.2 or later, and fail on HTTP errors instead of saving
# an error page as if it were the download.
CURL=(curl -fsSL --proto '=https' --tlsv1.2 --retry 3)

# Print $3 in color $2 on file descriptor $1. Color only reaches a
# terminal, and NO_COLOR (https://no-color.org) turns it off.
say() {
    if [ -z "${NO_COLOR:-}" ] && [ -t "$1" ]; then
        printf '\033[%sm%s\033[0m\n' "$2" "$3" >&"$1"
    else
        printf '%s\n' "$3" >&"$1"
    fi
}

error() { say 2 '0;31' "Error: $1"; exit 1; }
warn() { say 2 '1;33' "Warning: $1"; }
info() { say 1 '0;34' "$1"; }
success() { say 1 '0;32' "$1"; }

# Check for required commands
check_dependencies() {
    local missing_deps=()
    
    for cmd in curl tar chmod mkdir mv; do
        if ! command -v "$cmd" >/dev/null 2>&1; then
            missing_deps+=("$cmd")
        fi
    done
    
    if [ ${#missing_deps[@]} -ne 0 ]; then
        error "Required commands not found: ${missing_deps[*]}"
    fi
}

# Succeed if sudo can run here: cached credentials, or a terminal it can
# prompt on. Under curl | bash stdin is the script, so sudo asks on /dev/tty.
can_sudo() {
    command -v sudo >/dev/null 2>&1 || return 1
    sudo -n true 2>/dev/null && return 0
    { : </dev/tty; } 2>/dev/null && sudo -v
}

# Function to detect OS and architecture
detect_platform() {
    # Detect OS
    case "$(uname -s | tr '[:upper:]' '[:lower:]')" in
        linux*)
            OS="linux"
            ;;
        darwin*)
            OS="darwin"
            ;;
        *)
            error "Unsupported operating system: $(uname -s)"
            ;;
    esac
    
    # Detect architecture
    local arch
    arch=$(uname -m)
    case "${arch}" in
        x86_64|amd64)
            ARCH="amd64"
            ;;
        aarch64|arm64)
            ARCH="arm64"
            ;;
        *)
            error "Unsupported architecture: ${arch}"
            ;;
    esac
    
    PLATFORM="${OS}_${ARCH}"
    info "Detected platform: ${PLATFORM}"
}

# Function to get latest release version. releases/latest redirects to
# the newest tag's page, which avoids the GitHub API's rate limit.
get_latest_version() {
    info "Fetching latest release information..."
    
    local url
    if ! url=$("${CURL[@]}" -o /dev/null -w '%{url_effective}' "https://github.com/${GITHUB_REPO}/releases/latest"); then
        error "Failed to fetch latest release information"
    fi
    
    VERSION="${url##*/}"
    case "${VERSION}" in
        v[0-9]*) ;;
        *) error "Failed to determine latest version from ${url}" ;;
    esac
    
    info "Latest version: ${VERSION}"
}

# Function to create temporary directory with cleanup
setup_temp_dir() {
    TMP_DIR=$(mktemp -d)
    if [ ! -d "${TMP_DIR}" ]; then
        error "Failed to create temporary directory"
    fi
    
    # Set up cleanup trap
    trap 'rm -rf "${TMP_DIR}"' EXIT
}

# Print the SHA-256 of a file with whichever tool the system has
sha256_of() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | cut -d' ' -f1
    elif command -v shasum >/dev/null 2>&1; then
        shasum -a 256 "$1" | cut -d' ' -f1
    else
        error "Need sha256sum or shasum to verify the download"
    fi
}

# Function to download and verify release
download_release() {
    local archive="yts_${OS}_${ARCH}.tar.gz"
    local base_url="https://github.com/${GITHUB_REPO}/releases/download/${VERSION}"
    info "Downloading from: ${base_url}/${archive}"
    
    if ! "${CURL[@]}" "${base_url}/${archive}" -o "${TMP_DIR}/${archive}"; then
        error "Failed to download release"
    fi
    if ! "${CURL[@]}" "${base_url}/checksums.txt" -o "${TMP_DIR}/checksums.txt"; then
        error "Failed to download checksums"
    fi
    
    # Refuse to install anything that doesn't match the release's checksums
    local expected actual
    expected=$(awk -v f="${archive}" '$2 == f { print $1 }' "${TMP_DIR}/checksums.txt")
    if [ -z "${expected}" ]; then
        error "No checksum listed for ${archive}"
    fi
    actual=$(sha256_of "${TMP_DIR}/${archive}")
    if [ "${expected}" != "${actual}" ]; then
        error "Checksum mismatch for ${archive}: expected ${expected}, got ${actual}"
    fi
    info "Checksum verified"
    
    # Extract the archive
    if ! tar xzf "${TMP_DIR}/${archive}" -C "${TMP_DIR}"; then
        error "Failed to extract archive"
    fi
}

# Function to install the binary
install_binary() {
    info "Installing to ${INSTALL_DIR}..."

    # Without write access, use sudo only if the user can answer its prompt
    local run=()
    if ! mkdir -p "${INSTALL_DIR}" 2>/dev/null || [ ! -w "${INSTALL_DIR}" ]; then
        if [ "$(id -u)" -ne 0 ] && can_sudo; then
            run=(sudo)
            "${run[@]}" mkdir -p "${INSTALL_DIR}"
        else
            error "Can't write to ${INSTALL_DIR}. Run this from a terminal so sudo can ask for your password, or set YTS_INSTALL_DIR to a directory you own."
        fi
    fi

    # Copy beside the target, then rename over it: replacing a running
    # binary in place fails on Linux, and a rename is never half-written.
    local tmp="${INSTALL_DIR}/.yts.tmp.$$"
    "${run[@]+"${run[@]}"}" cp "${TMP_DIR}/yts" "${tmp}"
    "${run[@]+"${run[@]}"}" chmod 0755 "${tmp}"
    "${run[@]+"${run[@]}"}" mv -f "${tmp}" "${INSTALL_DIR}/yts"
}

# Print the line that puts INSTALL_DIR on PATH for the user's shell
path_hint() {
    case "$(basename "${SHELL:-}")" in
        zsh)  echo "  echo 'export PATH=\"${INSTALL_DIR}:\$PATH\"' >> ~/.zshrc" ;;
        # Terminal.app starts bash as a login shell, which reads .bash_profile
        bash) if [ "${OS}" = darwin ]; then rc=.bash_profile; else rc=.bashrc; fi
              echo "  echo 'export PATH=\"${INSTALL_DIR}:\$PATH\"' >> ~/${rc}" ;;
        fish) echo "  fish_add_path $(printf '%q' "${INSTALL_DIR}")" ;;
        *)    echo "  add ${INSTALL_DIR} to PATH in your shell's startup file" ;;
    esac
}

# Function to verify installation
verify_installation() {
    success "Installed yts ${VERSION} to ${INSTALL_DIR}/yts"

    case ":${PATH}:" in
        *":${INSTALL_DIR}:"* | *":${INSTALL_DIR}/:"*) ;;
        *)
            warn "${INSTALL_DIR} is not on your PATH. Add it, then open a new terminal:"
            path_hint
            return
            ;;
    esac

    # Another copy earlier on PATH would run instead of this one
    hash -r
    local found
    found=$(command -v yts || true)
    if [ -n "${found}" ] && [ "${found}" != "${INSTALL_DIR}/yts" ]; then
        warn "Another yts at ${found} comes first on your PATH, so it runs instead. Remove it with:"
        if [ -w "$(dirname "${found}")" ]; then
            echo "  rm $(printf '%q' "${found}")"
        else
            echo "  sudo rm $(printf '%q' "${found}")"
        fi
        return
    fi

    echo "Run 'yts --help' to get started"
}

# Main installation flow
main() {
    info "Installing YTS CLI..."
    
    case "${INSTALL_DIR}" in
        /*) ;;
        *) error "YTS_INSTALL_DIR must be an absolute path, got '${INSTALL_DIR}'" ;;
    esac
    check_dependencies
    detect_platform
    get_latest_version
    setup_temp_dir
    download_release
    install_binary
    verify_installation
}

# Run main installation
main
