#!/usr/bin/env bash
# Prepare a checkout: copy the env template, name the three secrets, check Docker.
# Does not create accounts, keys, or secret values.
set -euo pipefail
cd "$(dirname "$0")/.."

if [[ ! -f .env ]]; then
  cp .env.example .env
  echo "Copied .env.example to .env"
else
  echo ".env already exists; left it unchanged"
fi

echo
echo "Three secrets you must set yourself. This command does not create values:"
echo "  1. ANTHROPIC_API_KEY or OPENAI_API_KEY  (LiteLLM, on the host only)"
echo "  2. GITHUB_PAT or GITHUB_TOKEN           (the worker opens pull requests)"
echo "  3. FACTORY_ADMIN_TOKEN                  (replace the example; keep FACTORY_TOKEN the same)"
echo
echo "Scanner binaries are installed by: make sandbox"

if ! command -v docker >/dev/null 2>&1; then
  echo "Docker is not installed."
  exit 1
fi
if ! docker info >/dev/null 2>&1; then
  echo "Docker is installed, but the daemon is not reachable."
  exit 1
fi
if ! docker compose version >/dev/null 2>&1; then
  echo "Docker Compose v2 is not available."
  exit 1
fi
echo "Docker and Compose are available."
