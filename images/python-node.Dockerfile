# The toolchain for repositories in Python, TypeScript or both. Which images
# exist and how they are used: README.md
FROM ghcr.io/astral-sh/uv:0.14.0-python3.14-trixie-slim@sha256:e77ac878fd4efce2e1def4c187ce5c96b81ad57ef7a744adb29e668650479e02 AS uv
# The gates look for secrets with it.
FROM ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f AS gitleaks

FROM node:22-trixie-slim@sha256:45721e27b64d8e502e2f73c1662ecc4ec1e21da6c750402cbff7b508b4e42298
# libfaketime is for the fixed date of a specification.
RUN apt-get update && apt-get install --yes --no-install-recommends ca-certificates curl git libfaketime make procps tini \
  && rm -rf /var/lib/apt/lists/* && npm install --global pnpm@10.33.0 \
  && useradd --uid 10001 --no-create-home --home-dir /workspace/home tada
COPY --from=uv /usr/local/bin/uv /usr/local/bin/uvx /usr/local/bin/
ENV UV_PYTHON_INSTALL_DIR=/opt/python
RUN uv python install 3.14.11
COPY --from=gitleaks /usr/bin/gitleaks /usr/local/bin/gitleaks
USER 10001:10001
