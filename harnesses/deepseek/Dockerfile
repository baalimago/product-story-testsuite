# DeepSeek Harness (dsh) on top of a language image (BASE is
# psts-lang-<language>). dsh is a Node package that needs Node >= 24.9. Node
# gets its own folder and stays off PATH, so a Go, Rust or Java agent doesn't
# find a Node toolchain it wasn't given; /usr/local/bin/dsh runs dsh with it.
ARG BASE
FROM ${BASE}
ARG NODE_VERSION=24.11.1
ARG DSH_VERSION=latest
RUN set -eu; \
    case "$(uname -m)" in x86_64) arch=x64 ;; aarch64) arch=arm64 ;; *) echo "unsupported $(uname -m)"; exit 1 ;; esac; \
    mkdir -p /opt/dsh/node; \
    curl -fsSL "https://nodejs.org/dist/v${NODE_VERSION}/node-v${NODE_VERSION}-linux-${arch}.tar.gz" \
      | tar -xz -C /opt/dsh/node --strip-components=1; \
    PATH="/opt/dsh/node/bin:$PATH" npm install -g --prefix /opt/dsh --no-fund --no-audit "@deepseek-ai/dsh@${DSH_VERSION}"; \
    printf '#!/bin/sh\nexec /opt/dsh/node/bin/node /opt/dsh/lib/node_modules/@deepseek-ai/dsh/lib/bin.js "$@"\n' > /usr/local/bin/dsh; \
    chmod 755 /usr/local/bin/dsh; \
    rm -rf /root/.npm; \
    dsh --version
