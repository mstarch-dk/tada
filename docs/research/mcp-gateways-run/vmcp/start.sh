docker run -d "${L[@]}" "${N[@]}" --name mcpeval-gw --network-alias gw -v "$PWD/vmcp:/cfg:ro" \
  -e "TICKETS_AUTH=Bearer tickets-key-canary" -e "NOTES_AUTH=Bearer notes-key-canary" \
  ghcr.io/stacklok/toolhive/vmcp:v0.81.0 serve --config "/cfg/${CONFIG:-config.yaml}" --host 0.0.0.0 >/dev/null
sleep 6
