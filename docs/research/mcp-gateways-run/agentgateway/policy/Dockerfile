FROM python:3.13-slim
RUN pip install --no-cache-dir grpcio==1.76.0 grpcio-tools==1.76.0
WORKDIR /app
COPY ext_mcp.proto policy.py ./
RUN python -m grpc_tools.protoc -I. --python_out=. --grpc_python_out=. ext_mcp.proto
CMD ["python", "-u", "policy.py"]
