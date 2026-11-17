{{- define "quiet.fullname" -}}
{{- printf "%s-%s" .Release.Name .Chart.Name | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "quiet.labels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
{{- end -}}

{{- define "quiet.selector" -}}
app.kubernetes.io/name: {{ .root.Chart.Name }}
app.kubernetes.io/instance: {{ .root.Release.Name }}
app.kubernetes.io/component: {{ .role }}
{{- end -}}

{{- define "quiet.image" -}}
{{ .Values.image.repository }}:{{ .Values.image.tag | default .Chart.AppVersion }}
{{- end -}}

{{- define "quiet.secretName" -}}
{{ .Values.existingSecret | default (include "quiet.fullname" .) }}
{{- end -}}

{{- define "quiet.securityContext" -}}
runAsNonRoot: true
readOnlyRootFilesystem: true
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end -}}

{{- define "quiet.env" -}}
envFrom:
  - configMapRef:
      name: {{ include "quiet.fullname" . }}
env:
  - name: QUIET_DATABASE_URL
    valueFrom:
      secretKeyRef:
        name: {{ include "quiet.secretName" . }}
        key: database-url
  - name: QUIET_CLICKHOUSE_URL
    valueFrom:
      secretKeyRef:
        name: {{ include "quiet.secretName" . }}
        key: clickhouse-url
  - name: QUIET_SMTP_PASSWORD
    valueFrom:
      secretKeyRef:
        name: {{ include "quiet.secretName" . }}
        key: smtp-password
        optional: true
{{- end -}}

{{- define "quiet.deployment" -}}
{{- $root := .root -}}
{{- $values := index $root.Values .role -}}
apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ include "quiet.fullname" $root }}-{{ .role }}
  labels:
    {{- include "quiet.labels" $root | nindent 4 }}
    app.kubernetes.io/component: {{ .role }}
spec:
  replicas: {{ $values.replicas }}
  selector:
    matchLabels:
      {{- include "quiet.selector" . | nindent 6 }}
  template:
    metadata:
      labels:
        {{- include "quiet.selector" . | nindent 8 }}
      annotations:
        checksum/config: {{ toJson $root.Values.config | sha256sum }}
    spec:
      terminationGracePeriodSeconds: {{ add $root.Values.shutdownTimeoutSeconds 5 }}
      containers:
        - name: {{ .role }}
          image: {{ include "quiet.image" $root }}
          imagePullPolicy: {{ $root.Values.image.pullPolicy }}
          args: [{{ .role }}]
          {{- include "quiet.env" $root | nindent 10 }}
          ports:
            {{- if .port }}
            - name: http
              containerPort: {{ .port }}
            {{- end }}
            - name: metrics
              containerPort: 9090
          livenessProbe:
            httpGet:
              path: {{ .livenessPath }}
              port: {{ .livenessPort }}
          {{- if .readinessPath }}
          readinessProbe:
            httpGet:
              path: {{ .readinessPath }}
              port: http
          {{- end }}
          securityContext:
            {{- include "quiet.securityContext" $root | nindent 12 }}
          resources:
            {{- toYaml $values.resources | nindent 12 }}
{{- if .port }}
---
apiVersion: v1
kind: Service
metadata:
  name: {{ include "quiet.fullname" $root }}-{{ .role }}
  labels:
    {{- include "quiet.labels" $root | nindent 4 }}
spec:
  selector:
    {{- include "quiet.selector" . | nindent 4 }}
  ports:
    - name: http
      port: {{ .port }}
      targetPort: http
    - name: metrics
      port: 9090
      targetPort: metrics
{{- end }}
{{- end -}}
