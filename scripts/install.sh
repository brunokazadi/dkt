#!/usr/bin/env bash
set -euo pipefail

# ============================================================================
# install.sh — Download and install the latest dkt release.
#
# Usage:
#   curl -sSfL https://raw.githubusercontent.com/YOUR_USERNAME/dkt/main/scripts/install.sh | bash
#   curl -sSfL ... | bash -s -- --dir /custom/path
# ============================================================================

REPO="YOUR_USERNAME/dkt"
INSTALL_DIR="${HOME}/.local/bin"
BINARY="dkt"

RED='\033[0;31m'
GREEN='\033[0;32m'
CYAN='\033[0;36m'
NC='\033[0m'

# Parse flags.
while [[ $# -gt 0 ]]; do
  case "$1" in
    --dir) INSTALL_DIR="$2"; shift 2 ;;
    *) echo -e "${RED}Unknown flag: $1${NC}"; exit 1 ;;
  esac
done

# Detect OS and arch.
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64)  ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) echo -e "${RED}Unsupported architecture: $ARCH${NC}"; exit 1 ;;
esac

echo -e "${CYAN}Detecting system: ${OS}/${ARCH}${NC}"

# Find latest release tag.
echo -e "${CYAN}Fetching latest release...${NC}"
LATEST=$(curl -sSf "https://api.github.com/repos/${REPO}/releases/latest" | grep '"tag_name"' | sed -E 's/.*"v([^"]+)".*/\1/')

if [[ -z "$LATEST" ]]; then
  echo -e "${RED}Could not determine latest version.${NC}"
  echo "Install manually: https://github.com/${REPO}/releases"
  exit 1
fi

echo -e "${GREEN}Latest version: v${LATEST}${NC}"

# Build download URL.
TARBALL="${BINARY}_${LATEST}_${OS}_${ARCH}.tar.gz"
URL="https://github.com/${REPO}/releases/download/v${LATEST}/${TARBALL}"

# Download and extract.
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

echo -e "${CYAN}Downloading ${URL}...${NC}"
curl -sSfL "$URL" -o "${TMP}/${TARBALL}"

echo -e "${CYAN}Extracting...${NC}"
tar -xzf "${TMP}/${TARBALL}" -C "$TMP"

# Install.
mkdir -p "$INSTALL_DIR"
mv "${TMP}/${BINARY}" "${INSTALL_DIR}/${BINARY}"
chmod +x "${INSTALL_DIR}/${BINARY}"

echo ""
echo -e "${GREEN}dkt v${LATEST} installed to ${INSTALL_DIR}/${BINARY}${NC}"

# Check PATH.
if ! echo "$PATH" | tr ':' '\n' | grep -qx "$INSTALL_DIR"; then
  echo ""
  echo -e "${CYAN}Add this to your shell profile:${NC}"
  echo "  export PATH=\"${INSTALL_DIR}:\$PATH\""
fi

echo ""
echo "Run 'dkt --help' to get started."
echo "Run 'dkt env doctor' to verify Docker connectivity."
