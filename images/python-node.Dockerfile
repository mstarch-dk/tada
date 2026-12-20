# The toolchain for repositories in Python, TypeScript or both. Which images
# exist and how they are used: README.md
FROM node:22-trixie-slim@sha256:45721e27b64d8e502e2f73c1662ecc4ec1e21da6c750402cbff7b508b4e42298 AS node
FROM ghcr.io/astral-sh/uv:0.14.0-python3.14-trixie-slim@sha256:e77ac878fd4efce2e1def4c187ce5c96b81ad57ef7a744adb29e668650479e02 AS uv

FROM ghcr.io/openhands/agent-server:1.73.1-python@sha256:b3cd97e8080844fa57492c3e4d4c6468514a5aabaa02d92cba5cb3fa661f6667
USER root
# For the fixed date of a specification.
RUN apt-get update && apt-get install --yes --no-install-recommends libfaketime && rm -rf /var/lib/apt/lists/*
COPY --from=node /usr/local/bin/node /opt/node/bin/node
COPY --from=node /usr/local/lib/node_modules /opt/node/lib/node_modules
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /opt/node/bin/npm \
  && ln -s ../lib/node_modules/npm/bin/npx-cli.js /opt/node/bin/npx \
  && PATH=/opt/node/bin:$PATH npm install --global --prefix /opt/node pnpm@10.33.0
COPY --from=uv /usr/local/bin/uv /usr/local/bin/uvx /opt/uv/bin/
ENV PATH=/opt/uv/bin:/opt/node/bin:$PATH UV_PYTHON_INSTALL_DIR=/opt/python
RUN uv python install 3.14.11
USER openhands
