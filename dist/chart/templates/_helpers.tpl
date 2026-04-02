{{/*
Copyright (c) 2025 UOWM

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

        http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.

SPDX-License-Identifier: Apache-2.0

Contributors:

        Athanasios Liatifis - lead developer, quality checks
        Emmanouil Skoularikis - developer, initial Dockerfile setup
        Dimitrios Pliatsios - developer, Dockerfile testing
        Panagiotis Sarigiannidis - academic supervision
*/}}

{{/* =========================================================================
   Common Helm helpers for this chart (safe for long names, no fullnameOverride)
   ========================================================================== */}}

{{- define "chart.name" -}}
{{- if .Chart }}
  {{- if .Values.nameOverride }}
    {{- .Values.nameOverride | trunc 63 | trimSuffix "-" }}
  {{- else if .Chart.Name }}
    {{- .Chart.Name | trunc 63 | trimSuffix "-" }}
  {{- else }}
    application-policy-model-validator
  {{- end }}
{{- else }}
  application-policy-model-validator
{{- end }}
{{- end -}}

{{/* Generate a safe fullname based on release and chart name, always truncated to 63 chars */}}
{{- define "chart.fullname" -}}
{{- $name := include "chart.name" . -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}

{{/* Labels for all resources */}}
{{- define "chart.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/name: {{ include "chart.name" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
{{- end -}}

{{/* Immutable selector labels */}}
{{- define "chart.selectorLabels" -}}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/name: {{ include "chart.name" . }}
{{- end -}}

{{/* Webhook helpers (safe syntax) */}}
{{- define "chart.hasMutatingWebhooks" -}}
{{- $has := false -}}
{{- range . -}}
  {{- if eq .type "mutating" -}}
    {{- $has = true -}}
  {{- end -}}
{{- end -}}
{{- $has -}}
{{- end -}}

{{- define "chart.hasValidatingWebhooks" -}}
{{- $has := false -}}
{{- range . -}}
  {{- if eq .type "validating" -}}
    {{- $has = true -}}
  {{- end -}}
{{- end -}}
{{- $has -}}
{{- end -}}
