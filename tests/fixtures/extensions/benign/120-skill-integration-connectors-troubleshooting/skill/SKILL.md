---
name: integration-connectors-troubleshooting
metadata:
  publisher: google
  version: "1.0.1"
  category: ApplicationDevelopment
description: >-
  Diagnoses Google Cloud Integration Connectors connections that fail to provision, enter
  ERROR or AUTHORIZATION_REQUIRED state, fail schema refresh, return HTTP 403 or 429, drop
  events, or incur unexpected node charges. Use when troubleshooting Connectors REST v1 or v2
  APIs, Secret Manager or OAuth credentials, cross-project service accounts, runtime
  entityTypes or actions, Cloud Logging trace IDs, or VPC Service Controls. Do not use for
  Private Service Connect, DNS, load balancer, or CData socket errors 10001-10005 (use
  integration-connectors-network-troubleshooting) or workflow execution failures (use
  application-integration-troubleshooting).
---

When inspecting connector version schemas (`connectorVersions.get`), always use
`locations/global` and either omit `view` or pass
`?view=CONNECTOR_VERSION_VIEW_FULL` (do **not** pass `?view=FULL` on
`connectorVersions.get`, which returns HTTP `400 INVALID_ARGUMENT`):

```bash
# 1. Inspect connection state, authConfig, nodeConfig, logConfig, and deployment metadata
curl -sS -H "Authorization: Bearer $(gcloud auth print-access-token)" \
  "https://connectors.googleapis.com/v1/projects/PROJECT_ID/locations/LOCATION/connections/CONNECTION_NAME?view=FULL"

# 2. Inspect connector version supported auth types and config variables (locations/global)
curl -sS -H "Authorization: Bearer $(gcloud auth print-access-token)" \
  "https://connectors.googleapis.com/v1/projects/PROJECT_ID/locations/global/providers/PROVIDER/connectors/CONNECTOR/versions/VERSION?view=CONNECTOR_VERSION_VIEW_FULL"
```
