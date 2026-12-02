# pi (badlogic/pi-mono's coding agent) on top of a language image (BASE is
# psts-lang-<language>). pi is a Node program; it gets a Node of its own
# under /opt/pi so the agent's toolchain stays the language image's: a Go
# agent doesn't find node or npm on its PATH, a TypeScript agent keeps its
# own Node.
ARG BASE
FROM ${BASE}
ARG PI_VERSION=latest
ARG NODE_MAJOR=24
RUN set -eu; \
    case "$(uname -m)" in x86_64) arch=x64 ;; aarch64) arch=arm64 ;; *) echo "unsupported arch $(uname -m)"; exit 1 ;; esac; \
    url="https://nodejs.org/dist/latest-v${NODE_MAJOR}.x"; \
    file="$(curl -fsSL "$url/SHASUMS256.txt" | grep -o "node-v[0-9.]*-linux-${arch}.tar.gz" | head -n1)"; \
    mkdir -p /opt/pi/node; \
    curl -fsSL "$url/$file" | tar -xz -C /opt/pi/node --strip-components=1; \
    PATH="/opt/pi/node/bin:$PATH" npm install --global --prefix /opt/pi --no-fund --no-audit "@mariozechner/pi-coding-agent@${PI_VERSION}"; \
    printf '#!/bin/sh\nexec /opt/pi/node/bin/node /opt/pi/lib/node_modules/@mariozechner/pi-coding-agent/dist/cli.js "$@"\n' > /usr/local/bin/pi; \
    chmod 755 /usr/local/bin/pi; \
    pi --version
