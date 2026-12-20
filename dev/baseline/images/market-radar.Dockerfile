# Sandbox for market-radar. Build context: a clean checkout. The dependencies
# of that commit are installed here, so the sandbox needs no package sources.
FROM node:22-trixie-slim@sha256:45721e27b64d8e502e2f73c1662ecc4ec1e21da6c750402cbff7b508b4e42298 AS node

FROM ghcr.io/openhands/agent-server:1.73.1-python@sha256:b3cd97e8080844fa57492c3e4d4c6468514a5aabaa02d92cba5cb3fa661f6667
USER root
COPY --from=node /usr/local/bin/node /opt/node/bin/node
COPY --from=node /usr/local/lib/node_modules /opt/node/lib/node_modules
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /opt/node/bin/npm \
  && PATH=/opt/node/bin:$PATH npm install --global --prefix /opt/node pnpm@10.33.0
ENV PATH=/opt/node/bin:$PATH UV_PYTHON_INSTALL_DIR=/opt/python UV_LINK_MODE=copy
RUN uv python install 3.14
USER openhands
COPY --chown=openhands:openhands . /workspace/repo
WORKDIR /workspace/repo
RUN uv sync --locked && pnpm -C web install --frozen-lockfile
ENV UV_OFFLINE=1 UV_PYTHON_DOWNLOADS=never npm_config_offline=true
