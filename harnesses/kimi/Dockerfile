# Moonshot AI's Kimi Code CLI on top of a language image (BASE is
# psts-lang-<language>). It is an npm package that needs Node >= 22.19, so
# it gets a Node of its own in /opt/kimi: the language's toolchain (and its
# node, for TypeScript) stays as the language image has it.
ARG BASE
FROM ${BASE}
ARG NODE_VERSION=24.23.0
ARG KIMI_CODE_VERSION=latest
RUN set -eu; \
    case "$(uname -m)" in x86_64) arch=x64 ;; aarch64) arch=arm64 ;; *) echo "unsupported arch" >&2; exit 1 ;; esac; \
    mkdir -p /opt/kimi; \
    curl -fsSL "https://nodejs.org/dist/v${NODE_VERSION}/node-v${NODE_VERSION}-linux-${arch}.tar.gz" \
      | tar -xz -C /opt/kimi --strip-components=1; \
    PATH="/opt/kimi/bin:$PATH" npm install -g --prefix /opt/kimi --ignore-scripts --no-fund --no-audit \
      "@moonshot-ai/kimi-code@${KIMI_CODE_VERSION}"; \
    printf '#!/bin/sh\nexec /opt/kimi/bin/node /opt/kimi/lib/node_modules/@moonshot-ai/kimi-code/dist/main.mjs "$@"\n' \
      > /usr/local/bin/kimi; \
    chmod 755 /usr/local/bin/kimi; \
    kimi --version
