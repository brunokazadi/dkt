#!/usr/bin/env bash
set -euo pipefail

# ============================================================================
# setup.sh — Personalize the dkt repository with your GitHub username.
#
# Usage:
#   ./scripts/setup.sh your-github-username "Your Full Name"
#
# This replaces all placeholder values and initializes the Go module.
# Run once after cloning, then delete this script.
# ============================================================================

RED='\033[0;31m'
GREEN='\033[0;32m'
CYAN='\033[0;36m'
NC='\033[0m'

if [[ $# -lt 1 ]]; then
  echo -e "${RED}Usage: $0 <github-username> [full-name]${NC}"
  echo "  Example: $0 janedoe \"Jane Doe\""
  exit 1
fi

USERNAME="$1"
FULLNAME="${2:-$USERNAME}"

echo -e "${CYAN}Setting up dkt for github.com/${USERNAME}...${NC}"

# Replace placeholder username in all files
find . -type f \( -name "*.go" -o -name "*.yaml" -o -name "*.yml" -o -name "*.md" -o -name "*.mod" -o -name "Makefile" \) \
  -not -path "./.git/*" \
  -exec sed -i "s/YOUR_USERNAME/${USERNAME}/g" {} +

# Replace placeholder name in LICENSE
find . -type f -name "LICENSE" -exec sed -i "s/YOUR_NAME/${FULLNAME}/g" {} +

echo -e "${GREEN}✓${NC} Replaced YOUR_USERNAME → ${USERNAME}"
echo -e "${GREEN}✓${NC} Replaced YOUR_NAME → ${FULLNAME}"

# Re-initialize go module with correct path
if command -v go &> /dev/null; then
  rm -f go.sum
  go mod tidy 2>/dev/null || echo -e "${RED}⚠ go mod tidy failed — you may need to run it manually after installing deps${NC}"
  echo -e "${GREEN}✓${NC} Go module tidied"
else
  echo -e "${RED}⚠ Go not found — run 'go mod tidy' manually${NC}"
fi

echo ""
echo -e "${GREEN}Done!${NC} Next steps:"
echo "  1. git init && git add -A && git commit -m 'feat: initial scaffold'"
echo "  2. gh repo create ${USERNAME}/dkt --public --source=. --push"
echo "  3. make build && ./bin/dkt --help"
echo ""
echo "You can safely delete this script now: rm scripts/setup.sh"
