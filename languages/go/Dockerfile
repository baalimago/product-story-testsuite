# The Go toolchain image. Agents develop in it (with a harness layered on
# top) and implementations are built and started in it when graded.
FROM golang:1.27-bookworm
RUN apt-get update \
 && apt-get install -y --no-install-recommends git curl ca-certificates \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /workspace
