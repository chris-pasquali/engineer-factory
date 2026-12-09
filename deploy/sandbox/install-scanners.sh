#!/usr/bin/env bash
# Install Semgrep, gitleaks, OSV-Scanner, and Trivy into this image.
# No accounts. The factory verifier still pattern-matches the diff; it does not exec these.
set -euo pipefail

GITLEAKS_VERSION=8.24.3
OSV_VERSION=2.7.1
TRIVY_VERSION=0.77.0
SEMGREP_VERSION=1.188.0

arch="$(uname -m)"
case "$arch" in
  x86_64)
    gitleaks_arch=x64
    osv_arch=amd64
    trivy_deb="trivy_${TRIVY_VERSION}_Linux-64bit.deb"
    ;;
  aarch64 | arm64)
    gitleaks_arch=arm64
    osv_arch=arm64
    trivy_deb="trivy_${TRIVY_VERSION}_Linux-ARM64.deb"
    ;;
  *)
    echo "unsupported architecture: $arch" >&2
    exit 1
    ;;
esac

export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y --no-install-recommends ca-certificates curl python3 python3-pip

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

curl -fsSL -o "$tmp/gitleaks.tar.gz" \
  "https://github.com/gitleaks/gitleaks/releases/download/v${GITLEAKS_VERSION}/gitleaks_${GITLEAKS_VERSION}_linux_${gitleaks_arch}.tar.gz"
tar -xzf "$tmp/gitleaks.tar.gz" -C /usr/local/bin gitleaks
chmod 755 /usr/local/bin/gitleaks

curl -fsSL -o /usr/local/bin/osv-scanner \
  "https://github.com/google/osv-scanner/releases/download/v${OSV_VERSION}/osv-scanner_linux_${osv_arch}"
chmod 755 /usr/local/bin/osv-scanner

curl -fsSL -o "$tmp/trivy.deb" \
  "https://github.com/aquasecurity/trivy/releases/download/v${TRIVY_VERSION}/${trivy_deb}"
apt-get install -y "$tmp/trivy.deb"

if ! python3 -m pip install --no-cache-dir "semgrep==${SEMGREP_VERSION}"; then
  python3 -m pip install --no-cache-dir --break-system-packages "semgrep==${SEMGREP_VERSION}"
fi

rm -rf /var/lib/apt/lists/*
gitleaks version
osv-scanner --version
trivy --version
semgrep --version
