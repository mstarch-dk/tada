# The model proxy and the fake model. Build context: the root of tada.
FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
COPY dev/baseline /src
WORKDIR /src
RUN printf 'module baseline\n\ngo 1.27\n' >go.mod && CGO_ENABLED=0 go build -o /baseline .

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /baseline /baseline
ENTRYPOINT ["/baseline"]
