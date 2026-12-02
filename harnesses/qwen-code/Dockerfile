# Qwen Code on top of a language image (BASE is psts-lang-<language>).
# Qwen Code is a Node program. Its Node lives in /opt/qwen-node and is not
# on PATH, so a Go or Rust agent doesn't find a Node toolchain it wasn't
# given; /usr/local/bin/qwen calls it directly.
ARG BASE
FROM ${BASE}
ARG QWEN_CODE_VERSION=latest
ARG NODE_MAJOR=24
RUN set -eu; \
    case "$(uname -m)" in x86_64) arch=x64 ;; aarch64) arch=arm64 ;; *) echo "unsupported arch $(uname -m)"; exit 1 ;; esac; \
    dist="https://nodejs.org/dist/latest-v${NODE_MAJOR}.x"; \
    tgz="$(curl -fsSL "$dist/SHASUMS256.txt" | grep " node-v.*-linux-${arch}.tar.gz\$" | head -1)"; \
    name="${tgz##* }"; \
    curl -fsSL -o "/tmp/$name" "$dist/$name"; \
    (cd /tmp && echo "$tgz" | sha256sum -c -); \
    mkdir -p /opt/qwen-node; \
    tar -xzf "/tmp/$name" -C /opt/qwen-node --strip-components=1; \
    rm -f "/tmp/$name"; \
    PATH="/opt/qwen-node/bin:$PATH" npm install -g --prefix /opt/qwen-code --no-fund --no-audit "@qwen-code/qwen-code@${QWEN_CODE_VERSION}"; \
    printf '#!/bin/sh\nexec /opt/qwen-node/bin/node /opt/qwen-code/lib/node_modules/@qwen-code/qwen-code/cli-entry.js "$@"\n' > /usr/local/bin/qwen; \
    chmod 755 /usr/local/bin/qwen; \
    mkdir -p /etc/qwen-code; \
    printf '%s\n' '{"general":{"disableAutoUpdate":true,"disableUpdateNag":true},"privacy":{"usageStatisticsEnabled":false}}' > /etc/qwen-code/settings.json; \
    qwen --version
