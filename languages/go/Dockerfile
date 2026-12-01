# A language is only an environment: the toolchain the agent develops with
# and the base the service is built and run on when graded. psts.language
# is how the task names it.
FROM golang:1.27-bookworm
LABEL psts.language="Go 1.27"
# Dependency and compile caches, kept for a whole run (see languages/README.md).
LABEL psts.cache="/go/pkg/mod /root/.cache/go-build"
RUN apt-get update \
 && apt-get install -y --no-install-recommends git curl ca-certificates \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /workspace
