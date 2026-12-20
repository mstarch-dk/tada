# Development only: air compiles and runs the package in $PACKAGE from the
# source mounted at /src, and does so again after every change.
FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa
RUN CGO_ENABLED=0 go install github.com/air-verse/air@v1.67.7
ENV CGO_ENABLED=0 GOFLAGS=-buildvcs=false
WORKDIR /src
ENTRYPOINT ["air", "-c", "dev/live/air.toml"]
