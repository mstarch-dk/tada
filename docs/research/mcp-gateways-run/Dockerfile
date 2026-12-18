# Sample MCP servers, token issuer and test client in one image.
FROM python:3.13-alpine
RUN pip install --no-cache-dir cryptography==46.0.3
COPY server.py mcp.py probe.py /app/
WORKDIR /app
