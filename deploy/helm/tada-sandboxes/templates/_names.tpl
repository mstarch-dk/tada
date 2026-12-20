{{- define "sandboxes.namespace" -}}
{{- .Values.namespace | default (printf "%s-sandboxes" .Release.Namespace) -}}
{{- end -}}
