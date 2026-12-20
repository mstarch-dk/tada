# The image of tada's own services: one image, and the deployment chooses the
# binary. Build it from the repository root; see dev/kind/app.sh.
FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags '-s -w' -o /out/ ./cmd/api ./cmd/forwarder ./cmd/model-gateway ./cmd/orchestrator-worker

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/ /usr/local/bin/
