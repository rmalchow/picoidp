{{- define "picoidp.fullname" -}}
{{- if contains .Chart.Name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name .Chart.Name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}

{{- define "picoidp.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "picoidp.labels" -}}
{{ include "picoidp.selectorLabels" . }}
app.kubernetes.io/version: {{ .Values.image.tag | default .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
{{- end -}}

{{- define "picoidp.secretName" -}}
{{- .Values.secret.existingSecret | default (include "picoidp.fullname" .) -}}
{{- end -}}

{{- define "picoidp.cnpgName" -}}
{{- printf "%s-db" (include "picoidp.fullname" .) -}}
{{- end -}}

{{/* Every refusal in one place, rendered by the Deployment. */}}
{{- define "picoidp.validate" -}}
{{- $db := .Values.database -}}
{{- if not .Values.baseURL -}}
{{- fail "baseURL is required (IDP_BASE_URL, e.g. https://idp.example.com)" -}}
{{- end -}}
{{- if not (has $db.type (list "sqlite" "postgres")) -}}
{{- fail (printf "database.type must be sqlite or postgres (got %q)" $db.type) -}}
{{- end -}}
{{- if and (eq $db.type "sqlite") (gt (int .Values.replicaCount) 1) -}}
{{- fail "replicaCount > 1 needs database.type postgres: SQLite serves one instance" -}}
{{- end -}}
{{- if eq $db.type "postgres" -}}
{{- if $db.postgres.cnpg.enabled -}}
{{- if not (.Capabilities.APIVersions.Has "postgresql.cnpg.io/v1") -}}
{{- fail "database.postgres.cnpg.enabled needs the CloudNativePG operator (CRD postgresql.cnpg.io/v1), see https://cloudnative-pg.io/documentation/current/installation_upgrade/" -}}
{{- end -}}
{{- else if not $db.postgres.existingSecret -}}
{{- fail "database.type postgres needs database.postgres.existingSecret (a Secret with the connection URL) or database.postgres.cnpg.enabled" -}}
{{- end -}}
{{- end -}}
{{- if not .Values.secret.existingSecret -}}
{{- range list "IDP_PASSWORD_PEPPER" "IDP_KEY_ENCRYPTION_KEY" "IDP_SMTP_URL" -}}
{{- if not (index $.Values.secret.values .) -}}
{{- fail (printf "secret.values.%s is required without secret.existingSecret" .) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
