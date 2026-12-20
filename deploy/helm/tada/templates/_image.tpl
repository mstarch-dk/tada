{{/* tada's own image. A tag can be moved to other contents, a digest cannot (threat T16). */}}
{{- define "tada.image" -}}
{{- $image := required "image is not set: give tada's image with its digest" .Values.image -}}
{{- if not (regexMatch "@sha256:[0-9a-f]{64}$" $image) -}}
{{- fail (printf "image %q has no digest: write name@sha256:digest" $image) -}}
{{- end -}}
{{- $image -}}
{{- end -}}
