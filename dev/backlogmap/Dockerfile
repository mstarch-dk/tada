# Graphviz for the backlog map. dot.sh builds it and runs it without network.
FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
RUN apk add --no-cache graphviz font-dejavu
USER 65534:65534
ENTRYPOINT ["dot"]
