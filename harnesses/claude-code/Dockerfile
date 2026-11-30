# Claude Code on top of a language image (BASE is psts-lang-<language>).
# The agent runs as the host user with HOME=/tmp/home, so the binary is
# installed system-wide.
ARG BASE
FROM ${BASE}
ARG CLAUDE_CODE_VERSION=latest
RUN curl -fsSL https://claude.ai/install.sh | bash -s ${CLAUDE_CODE_VERSION} \
 && cp -L /root/.local/bin/claude /usr/local/bin/claude \
 && chmod 755 /usr/local/bin/claude \
 && claude --version
