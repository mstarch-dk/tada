# The image of tada's own services: one image, and the deployment chooses the
# binary. Build it from the repository root; see dev/kind/app.sh.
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
RUN CGO_ENABLED=0 go build -tags "$TAGS" -trimpath -ldflags '-s -w' -o /out/ ./cmd/api ./cmd/audit-copier ./cmd/docker-proxy ./cmd/forwarder ./cmd/model-gateway ./cmd/orchestrator-worker

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/ /usr/local/bin/
