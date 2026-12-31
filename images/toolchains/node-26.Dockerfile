# Node 26 with npm and pnpm.
# packages: libatomic1
COPY --from=node:26.15.1-trixie-slim@sha256:a74d637856659a6f5bb7e8e815a0c9c0be1901711ae0d0279c1e8a53e8d0c27e /usr/local/ /usr/local/
# yarn is a link to a directory that stays behind.
RUN rm -f /usr/local/bin/yarn /usr/local/bin/yarnpkg && npm install --global pnpm@10.33.0
