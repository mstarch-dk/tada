# Node 22 with npm and pnpm.
# packages: libatomic1
COPY --from=node:22.24.0-trixie-slim@sha256:45721e27b64d8e502e2f73c1662ecc4ec1e21da6c750402cbff7b508b4e42298 /usr/local/ /usr/local/
# yarn is a link to a directory that stays behind.
RUN rm -f /usr/local/bin/yarn /usr/local/bin/yarnpkg && npm install --global pnpm@10.33.0
