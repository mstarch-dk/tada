{{/* tada's own image. A tag can be moved to other contents, a digest cannot (threat T16). */}}
{{- define "tada.image" -}}
{{- include "tada.withDigest" (required "image is not set: give tada's image with its digest" .Values.image) -}}
{{- end -}}
{{- define "tada.workerImage" -}}
{{- include "tada.withDigest" (required "orchestratorWorker.image is not set: give the image with git and its digest" .Values.orchestratorWorker.image) -}}
{{- end -}}
{{- define "tada.withDigest" -}}
{{- $image := . -}}
{{- if not (regexMatch "@sha256:[0-9a-f]{64}$" $image) -}}
{{- fail (printf "image %q has no digest: write name@sha256:digest" $image) -}}
{{- end -}}
{{- $image -}}
{{- end -}}
