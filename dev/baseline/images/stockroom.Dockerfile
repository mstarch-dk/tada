# Sandbox for the fixture go-stockroom. Build context: a clean checkout.
FROM golang:1.27.5 AS go
FROM golangci/golangci-lint:v2.16.0 AS lint

FROM ghcr.io/openhands/agent-server:1.73.1-python@sha256:b3cd97e8080844fa57492c3e4d4c6468514a5aabaa02d92cba5cb3fa661f6667
COPY --from=go /usr/local/go /usr/local/go
COPY --from=lint /usr/bin/golangci-lint /usr/local/bin/golangci-lint
ENV PATH=/usr/local/go/bin:$PATH GOTOOLCHAIN=local GOPROXY=off GOFLAGS=-buildvcs=false GOLANGCI_LINT=golangci-lint
COPY --chown=openhands:openhands . /workspace/repo
WORKDIR /workspace/repo
