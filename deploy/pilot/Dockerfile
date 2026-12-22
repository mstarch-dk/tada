# Two images that only the pilot needs. `pilot deploy` builds them; the context
# has the programs orchestrator-worker and integrations, from the image of tada, and migrations.

# The services' own image has no docker and ssh, with which the worker reaches
# the sandbox server, and no git, with which it and integrations read and write
# repositories. integrations gets neither the key for SSH nor a way there.
FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf AS worker
# upgrade: the fixes since the base image was made. `pilot deploy` builds this
# anew each time, because Docker would keep the old layer.
RUN apk upgrade --no-cache && apk add --no-cache git openssh-client-default && adduser -D -u 65532 tada
COPY --from=docker:29-dind@sha256:13e787938caa6db4659ffe840640dddf1c406e2cff139d315df75c3407345ca5 /usr/local/bin/docker /usr/local/bin/docker
COPY ssh_config /etc/ssh/ssh_config
COPY orchestrator-worker integrations /usr/local/bin/
USER tada
CMD ["orchestrator-worker"]

FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS goose
ARG GOOSE_VERSION
RUN CGO_ENABLED=0 go install "github.com/pressly/goose/v3/cmd/goose@$GOOSE_VERSION"

FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf AS migrations
RUN apk upgrade --no-cache
COPY --from=goose /go/bin/goose /usr/local/bin/goose
COPY migrations /migrations
ENV GOOSE_DRIVER=postgres GOOSE_MIGRATION_DIR=/migrations
USER nobody
CMD ["goose", "up"]
