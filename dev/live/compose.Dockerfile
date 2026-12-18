# Development only: air compiles and runs the package in $PACKAGE from the
# source mounted at /src, and does so again after every change.
FROM golang:1.27.5-alpine
RUN CGO_ENABLED=0 go install github.com/air-verse/air@v1.67.7
ENV CGO_ENABLED=0 GOFLAGS=-buildvcs=false
WORKDIR /src
ENTRYPOINT ["air", "-c", "dev/live/air.toml"]
