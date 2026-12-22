# The agent for the sandboxes of tada. Everything of it is in /opt/tada, so an
# image with the toolchain of a product gets it with
#
#   COPY --from=<this image> /opt/tada /opt/tada
#
# and needs only git and bash itself. In a cluster, env-builder appends the
# layers of the stage layer instead, which has nothing else. Build it from the
# repository root:
#
#   docker build -f images/agent/Dockerfile .
#   docker build -f images/agent/Dockerfile --target layer .
FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/agent-runner cmd/agent-runner
COPY internal internal
# The cache mount only saves time: after a small change Go compiles what changed.
# With an empty one, the programs are the same. Its id keeps other projects out.
RUN --mount=type=cache,id=tada-go-build,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/agent-runner ./cmd/agent-runner

# The published image also has a browser, Docker and the command-line tools of
# other vendors (ADR-0003). Only the server is taken from it, unchanged, and
# tmux, which its terminal needs. Its libraries come along, for other images.
FROM ghcr.io/openhands/agent-server:1.73.1-python@sha256:b3cd97e8080844fa57492c3e4d4c6468514a5aabaa02d92cba5cb3fa661f6667 AS openhands
USER root
RUN set -eu; \
    mkdir -p /out/bin /out/lib; \
    cp /usr/local/bin/openhands-agent-server /out/bin/; \
    cp -L /usr/bin/tmux /out/lib/; \
    ldd /usr/bin/tmux | grep -o '/[^ ]*' | xargs -I{} cp -L {} /out/lib/; \
    loader=$(basename "$(ldd /usr/bin/tmux | grep -o '/[^ ]*ld-linux[^ ]*')"); \
    printf '#!/bin/sh\nexec /opt/tada/lib/%s --library-path /opt/tada/lib /opt/tada/lib/tmux "$@"\n' "$loader" > /out/bin/tmux; \
    mkdir /out/licenses; \
    for package in tmux libevent-core-2.1-7t64 libjemalloc2 libsystemd0 libtinfo6 libc6 libcap2 libgcc-s1 libstdc++6; do \
        cp "/usr/share/doc/$package/copyright" "/out/licenses/$package"; \
    done; \
    chmod -R a+rX,go-w /out; chmod 755 /out/bin/*

FROM scratch AS layer
COPY --from=openhands /out/ /opt/tada/
COPY --from=build /out/agent-runner /opt/tada/bin/
COPY THIRD_PARTY_NOTICES.md /opt/tada/licenses/

FROM golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a
COPY --from=layer /opt/tada /opt/tada
USER 10001:10001
CMD ["/opt/tada/bin/agent-runner", "init"]
