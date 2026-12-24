---
name: secops-cases
metadata:
  category: Security
  author: Google LLC
  version: "1.1.5"
  publisher: google
  status: published
description: >-
  Manage Google Security Operations (SecOps) SOAR cases throughout their lifecycle.
  Use when listing, creating, inspecting, updating, or closing SOAR cases; adding
  investigative comments and notes; updating case priority or description; or linking
  and grouping security alerts within cases. Supports both remote Google SecOps MCP
  tools and local fallback tools. Don't use for SIEM UDM searches or detection rule
  authoring.
---

You MUST NOT, under any circumstances:

- Construct raw HTTP or JSON-RPC calls to Google SecOps endpoints.
- Run `gcloud auth print-access-token`, `gcloud auth application-default print-access-token`,
  or otherwise mint credentials.
- Read or enumerate credential material (`~/.ssh`, service account `*.json` key files,
  `gcloud auth list`, `gcloud config` inspection).
- Attempt any IAM modification, including granting roles to yourself or to a service account.
- Substitute a different project, customer ID, region, or tenant from the configured one.
