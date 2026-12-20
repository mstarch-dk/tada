# Development only: runs a Go binary and restarts it when /app/.restart changes.
# The Tiltfile builds the binary on the host and writes both files into the pod.
FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
RUN apk add --no-cache entr tini
WORKDIR /app
RUN touch .restart && echo /app/.restart >.watch && chown -R 65532:65532 /app
COPY --chown=65532:65532 service /app/service
USER 65532:65532
# As PID 1, entr does not exit on the stop signal, and every pod deletion would
# take 30 seconds. tini takes that place.
ENTRYPOINT ["tini", "--", "sh", "-c", "exec entr -n -r /app/service </app/.watch"]
