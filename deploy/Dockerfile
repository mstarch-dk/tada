# The image of tada's own services: one image, and the deployment chooses the
# binary. Build it from the repository root; see dev/kind/app.sh.
# The pages of web/, which api serves where WEB_DIR is set (ADR-0035).
FROM node:26.15.0-alpine3.24@sha256:5ad993aa6dbdfde1ee44f2e9d3cfba127e9985815965d4269b7ade77b54a8392 AS web
WORKDIR /web
COPY web/package.json web/package-lock.json web/.npmrc ./
RUN npm ci
COPY web ./
RUN npm run build

FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
COPY definitions definitions
COPY deploy/package-mirror deploy/package-mirror
COPY images images
# Empty for a release. dev/kind/app.sh sets devauth, the development login.
ARG TAGS=""
# The cache mount only saves time: after a small change Go compiles what changed.
# With an empty one, the programs are the same. Its id keeps other projects out.
RUN --mount=type=cache,id=tada-go-build,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -tags "$TAGS" -trimpath -ldflags '-s -w' -o /out/ ./cmd/api ./cmd/audit-copier ./cmd/backlog-tools ./cmd/docker-proxy ./cmd/env-builder ./cmd/forwarder ./cmd/integrations ./cmd/mcp-gateway ./cmd/model-gateway ./cmd/orchestrator-worker ./cmd/protection ./cmd/sandbox-launcher

# For orchestrator-worker, integrations and env-builder, which read and write
# repositories with git. The other services need no program but their own, so
# they do not get it.
# tini is the first process of their pods: git leaves its helpers behind when it
# fails, and somebody must collect them. Compose has init: true for this.
FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf AS worker
# The fixes since the base image was made. Docker keeps this layer: when `make
# scan` finds newer ones, build once with --target worker --no-cache-filter worker.
RUN apk upgrade --no-cache && apk add --no-cache git tini
COPY --from=build /out/env-builder /out/integrations /out/orchestrator-worker /usr/local/bin/
USER 65532:65532

# The last stage is the image of everything else.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/ /usr/local/bin/
COPY --from=web /web/dist /usr/share/tada/web
