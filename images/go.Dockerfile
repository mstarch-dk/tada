# The toolchain for repositories in Go. Which images exist and how they are
# used: README.md
FROM golangci/golangci-lint:v2.16.0@sha256:8e228091f8898f4c47250baee41ec2a45efe3a4e8d34872a3d041b05ce86ff93 AS lint
# The gates look for secrets with it.
FROM ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f AS gitleaks

FROM golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a
RUN apt-get update && apt-get install --yes --no-install-recommends tini && rm -rf /var/lib/apt/lists/* \
  && useradd --uid 10001 --no-create-home --home-dir /workspace/home tada
COPY --from=lint /usr/bin/golangci-lint /usr/local/bin/golangci-lint
COPY --from=gitleaks /usr/bin/gitleaks /usr/local/bin/gitleaks
USER 10001:10001
