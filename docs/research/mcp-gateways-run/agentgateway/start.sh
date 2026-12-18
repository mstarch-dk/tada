[ "${CONFIG:-}" != hook.yaml ] || docker run -d "${L[@]}" "${N[@]}" --name mcpeval-policy --network-alias policy mcpeval-policy >/dev/null
docker run -d "${L[@]}" "${N[@]}" --name mcpeval-gw --network-alias gw -v mcpeval-keys:/keys:ro \
  -v "$PWD/agentgateway:/cfg:ro" ghcr.io/agentgateway/agentgateway:v1.8.1 -f "/cfg/${CONFIG:-config.yaml}" >/dev/null
sleep 3
