# Google's Gemini CLI on top of a language image (BASE is psts-lang-<language>).
# It is a Node program: Node is installed from nodejs.org unless the image
# already has Node 20 or newer (the typescript image does).
ARG BASE
FROM ${BASE}
ARG GEMINI_CLI_VERSION=latest
ARG NODE_VERSION=22.23.0
RUN set -eu; \
    if ! node -e 'process.exit(+process.versions.node.split(".")[0] >= 20 ? 0 : 1)' 2>/dev/null; then \
      case "$(uname -m)" in x86_64) a=x64 ;; aarch64) a=arm64 ;; *) echo "no node for $(uname -m)"; exit 1 ;; esac; \
      curl -fsSL "https://nodejs.org/dist/v${NODE_VERSION}/node-v${NODE_VERSION}-linux-${a}.tar.gz" \
        | tar -xz -C /usr/local --strip-components=1 --exclude CHANGELOG.md --exclude LICENSE --exclude README.md; \
    fi; \
    npm install -g --no-fund --no-audit "@google/gemini-cli@${GEMINI_CLI_VERSION}"; \
    npm cache clean --force; \
    gemini --version
