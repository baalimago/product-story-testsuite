# clai (github.com/baalimago/clai) on top of a language image (BASE is
# psts-lang-<language>). Built static with go install in a Go stage, so the
# language image needs no Go. clai's file tools wrap system programs and only
# load when they are on PATH, so those are installed too.
ARG BASE
FROM golang:1 AS clai
ARG CLAI_VERSION=latest
RUN CGO_ENABLED=0 GOBIN=/out go install github.com/baalimago/clai@${CLAI_VERSION}

FROM ${BASE}
COPY --from=clai /out/clai /usr/local/bin/clai
RUN set -eu; \
    tools="ripgrep tree jq file rsync"; \
    if command -v apt-get >/dev/null; then \
      apt-get update && apt-get install -y --no-install-recommends $tools && rm -rf /var/lib/apt/lists/*; \
    elif command -v apk >/dev/null; then \
      apk add --no-cache $tools; \
    fi; \
    clai version
