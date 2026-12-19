# The model proxy and the fake model. Build context: the root of tada.
FROM golang:1.27.5-alpine AS build
COPY dev/baseline /src
WORKDIR /src
RUN printf 'module baseline\n\ngo 1.27\n' >go.mod && CGO_ENABLED=0 go build -o /baseline .

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /baseline /baseline
ENTRYPOINT ["/baseline"]
