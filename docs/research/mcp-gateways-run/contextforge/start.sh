docker volume create mcpeval-state >/dev/null
docker run --rm -v mcpeval-state:/state mcpeval sh -c 'rm -f /state/*; chmod 777 /state'
docker run -d "${L[@]}" "${N[@]}" --name mcpeval-gw --network-alias gw -v mcpeval-keys:/keys:ro -v "$PWD/contextforge:/cfg:ro" \
  -e HOST=0.0.0.0 -e DATABASE_URL=sqlite:////tmp/mcp.db -e CACHE_TYPE=memory -e JWT_ALGORITHM=RS256 \
  -e JWT_PUBLIC_KEY_PATH=/keys/issuer.pub -e JWT_PRIVATE_KEY_PATH=/keys/issuer.pem -e JWT_ISSUER=http://issuer:8000 -e JWT_AUDIENCE=mcp-gateway \
  -e JWT_SECRET_KEY="$(openssl rand -hex 24)" -e AUTH_ENCRYPTION_SECRET="$(openssl rand -hex 24)" \
  -e DEFAULT_USER_PASSWORD=Canary-Passw0rd-User! -e PLATFORM_ADMIN_EMAIL=admin@example.com -e PLATFORM_ADMIN_PASSWORD=Canary-Passw0rd-Eval! \
  -e MCPGATEWAY_UI_ENABLED=false -e MCPGATEWAY_ADMIN_API_ENABLED=false -e SSRF_ALLOW_PRIVATE_NETWORKS=true -e GUNICORN_WORKERS=1 \
  -e AUDIT_TRAIL_ENABLED=true -e PERMISSION_AUDIT_ENABLED=true -e PLUGINS_ENABLED="${PLUGINS:-false}" -e PLUGINS_CONFIG_FILE=/cfg/plugins.yaml \
  ghcr.io/ibm/mcp-context-forge:v1.1.3 >/dev/null
for _ in $(seq 60); do docker logs mcpeval-gw 2>&1 | grep -q "Application startup complete" && break; docker ps -q --filter name=mcpeval-gw | grep -q . || { docker logs mcpeval-gw 2>&1 | tail -3; exit 1; }; sleep 1; done
docker run --rm "${N[@]}" -v mcpeval-keys:/keys:ro -v mcpeval-state:/state -v "$PWD/contextforge:/cfg:ro" -e PYTHONPATH=/app mcpeval python /cfg/setup.py
