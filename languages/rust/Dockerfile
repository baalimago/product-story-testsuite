# A language is only an environment: the toolchain the agent develops with
# and the base the service is built and run on when graded. psts.language
# is how the task names it.
FROM rust:1-bookworm
LABEL psts.language="Rust (stable, with cargo)"
# Dependency and compile caches, kept for a whole run (see languages/README.md).
LABEL psts.cache="/usr/local/cargo/registry /usr/local/cargo/git"
RUN apt-get update \
 && apt-get install -y --no-install-recommends git curl ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && cargo --version
WORKDIR /workspace
