# The allowlist is a start argument, so one process serves one run. TOKEN= tests the default.
docker run -d "${L[@]}" "${N[@]}" --name mcpeval-gw --network-alias gw -e DOCKER_MCP_ALLOW_INSECURE_REMOTE_URLS=1 \
  ${TOKEN--e MCP_GATEWAY_AUTH_TOKEN=run-a-token} \
  -v "$PWD/docker/catalog.yaml:/root/.docker/mcp/catalogs/tada.yaml:ro" -v "$PWD/docker/canary-secrets.txt:/secrets.txt:ro" \
  docker/mcp-gateway:v0.44.3 --catalog=tada.yaml --servers=tickets,notes --secrets=/secrets.txt \
  --static=true --transport=streaming --port=8811 --log-calls --verbose ${EXTRA:---tools=read_ticket,big_output,search_notes,injected_note} >/dev/null
sleep 6
