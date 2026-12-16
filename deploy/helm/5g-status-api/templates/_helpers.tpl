{{- define "api.name" -}}{{ .Release.Name }}-api{{- end -}}
{{- define "mongo.name" -}}{{ .Release.Name }}-mongo{{- end -}}
{{- define "common.labels" -}}
app.kubernetes.io/part-of: 5g-status-api
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
{{- end -}}
