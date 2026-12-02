# OpenCode on top of a language image (BASE is psts-lang-<language>).
# The standalone binary from npm's per-platform package (what `npm i -g
# opencode-ai` installs), fetched with curl so no Node is needed. Linux
# glibc build; the language images are Debian or Ubuntu based. OpenCode's
# grep and glob tools run ripgrep and would download it on first use
# otherwise.
ARG BASE
FROM ${BASE}
ARG OPENCODE_VERSION=latest
RUN set -eu; \
    case "$(uname -m)" in \
      x86_64) arch=x64 ;; \
      aarch64|arm64) arch=arm64 ;; \
      *) echo "opencode: unsupported arch $(uname -m)" >&2; exit 1 ;; \
    esac; \
    v="$OPENCODE_VERSION"; \
    if [ "$v" = latest ]; then \
      v="$(curl -fsSL https://registry.npmjs.org/opencode-ai/latest | sed -n 's/.*"version":"\([^"]*\)".*/\1/p')"; \
    fi; \
    mkdir -p /tmp/opencode; \
    curl -fsSL "https://registry.npmjs.org/opencode-linux-${arch}/-/opencode-linux-${arch}-${v}.tgz" | tar -xz -C /tmp/opencode; \
    install -m 755 /tmp/opencode/package/bin/opencode /usr/local/bin/opencode; \
    rm -rf /tmp/opencode; \
    if ! command -v rg >/dev/null; then \
      apt-get update -qq && apt-get install -y -qq --no-install-recommends ripgrep && rm -rf /var/lib/apt/lists/*; \
    fi; \
    opencode --version
