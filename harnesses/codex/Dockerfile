# OpenAI Codex CLI on top of a language image (BASE is psts-lang-<language>).
# The static musl build from the GitHub release, so no Node is needed.
ARG BASE
FROM ${BASE}
ARG CODEX_VERSION=latest
RUN set -eu; \
    arch="$(uname -m)"; \
    case "$CODEX_VERSION" in \
      latest) url="https://github.com/openai/codex/releases/latest/download" ;; \
      *) url="https://github.com/openai/codex/releases/download/rust-v${CODEX_VERSION}" ;; \
    esac; \
    curl -fsSL "$url/codex-${arch}-unknown-linux-musl.tar.gz" | tar -xz -C /tmp; \
    install -m 755 "/tmp/codex-${arch}-unknown-linux-musl" /usr/local/bin/codex; \
    rm -f "/tmp/codex-${arch}-unknown-linux-musl"; \
    codex --version
