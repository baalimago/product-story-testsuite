# A language is only an environment: the toolchain the agent develops with
# and the base the service is built and run on when graded. psts.language
# is how the task names it.
FROM node:24-bookworm
LABEL psts.language="TypeScript (Node.js 24)"
# Dependency and compile caches, kept for a whole run (see languages/README.md).
LABEL psts.cache="/root/.npm"
RUN apt-get update \
 && apt-get install -y --no-install-recommends git curl ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && npm install -g typescript@5 \
 && tsc --version
WORKDIR /workspace
