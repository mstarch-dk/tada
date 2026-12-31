# Python 3.14 with uv, which downloads it and checks its hash.
COPY --from=ghcr.io/astral-sh/uv:0.14.0-python3.14-trixie-slim@sha256:e77ac878fd4efce2e1def4c187ce5c96b81ad57ef7a744adb29e668650479e02 /usr/local/bin/uv /usr/local/bin/uvx /usr/local/bin/
ENV UV_PYTHON_INSTALL_DIR=/opt/python
RUN uv python install 3.14.11
