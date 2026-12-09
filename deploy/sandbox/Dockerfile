# Runner sandbox image for agent adapters (M0/M3).
# Secrets policy: only scoped git token + gateway virtual key at runtime.
FROM golang:1.22-bookworm

RUN apt-get update && apt-get install -y --no-install-recommends \
    git curl ca-certificates python3 \
    && rm -rf /var/lib/apt/lists/*

# Optional: install Claude Code CLI when building with CLAUDE_CODE=1
ARG CLAUDE_CODE=0
RUN if [ "$CLAUDE_CODE" = "1" ]; then \
      npm_config_yes=true bash -lc 'curl -fsSL https://deb.nodesource.com/setup_22.x | bash -' && \
      apt-get install -y nodejs && \
      npm install -g @anthropic-ai/claude-code || true; \
    fi

# Semgrep, gitleaks, OSV-Scanner, and Trivy. Set INSTALL_SCANNERS=0 to skip the download.
ARG INSTALL_SCANNERS=1
COPY deploy/sandbox/install-scanners.sh /tmp/install-scanners.sh
RUN if [ "$INSTALL_SCANNERS" = "1" ]; then bash /tmp/install-scanners.sh; fi \
    && rm -f /tmp/install-scanners.sh

WORKDIR /workspace
# Non-root user for sandbox runs
RUN useradd -m -u 10001 factory && chown -R factory:factory /workspace
USER factory

# Entry is provided by the runner supervisor (M3). Spike uses host `make spike`.
CMD ["sleep", "infinity"]
