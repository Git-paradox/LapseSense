# LapseSense Security Review and Threat Model

**Review version:** 1.1  
**Review date:** 2026-12-28  
**Scope:** Architecture and controls updated through API authentication, role authorization, request rate limiting, and body/header size enforcement on the current `main` branch.  
**Security posture:** Local-development only. This review is not a penetration test, compliance assessment, or production-readiness approval.

## 1. Executive summary

LapseSense is a software-only industrial digital twin. Its current deployment is designed for one developer on a trusted local machine. PostgreSQL and Mosquitto ports are bound to loopback by Docker Compose, and the Go HTTP API binds to `127.0.0.1:8080` by default. The HTTP API now requires distinct operator and analytics bearer keys, with route-level role restrictions. A per-source-IP token bucket and bounded request/header sizes reduce basic HTTP abuse. These controls are a local-development baseline, not a production identity, audit, or edge-protection solution. MQTT still permits anonymous access in the local broker configuration. The development database uses a documented fallback password. These choices are convenient for a local demo but are not suitable for an untrusted network.

The highest-priority HTTP risks are exposure or compromise of the development API keys and the browser-visible operator key. The operator key authorizes dashboard reads and workflow changes; the analytics key is restricted to machine inventory/telemetry reads and prediction ingestion. The dashboard key is embedded in the Vite bundle and must never be treated as a production secret. CORS remains a browser policy, not an authorization boundary. The API rate limiter is keyed by the direct TCP peer address and deliberately ignores forwarding headers; behind a reverse proxy, requests may share one bucket until a trusted-proxy design is implemented.

The second major risk is untrusted MQTT publication. Anonymous broker access allows any process that can reach the local broker to publish telemetry. The consumer validates the event schema and topic identity, but it does not authenticate the publisher or cryptographically establish the origin of an event. A forged event can therefore pollute the simulator's telemetry history and downstream model inputs.

No physical equipment is connected, and the platform must remain unable to issue physical machine commands. The threat model treats simulator telemetry, model output, and maintenance records as synthetic software data, not verified physical observations.

## 2. System and security objectives

### In-scope components

- Python simulator and analytics worker.
- Mosquitto MQTT broker and its local configuration.
- Go MQTT consumer, HTTP API, SSE stream, and PostgreSQL storage layer.
- PostgreSQL database and Docker Compose network/volumes.
- React + TypeScript dashboard.
- GitHub repository, CI workflows, dependencies, and release artifacts.
- Local operator/developer workstation and its environment variables/files.

### Assets to protect

| Asset | Security objective | Impact if compromised |
|---|---|---|
| Telemetry history and machine/run registry | Integrity, availability, appropriate confidentiality | Forged or deleted history, misleading analytics, data disclosure |
| Predictions, model metadata, and alert evidence | Integrity and provenance | False alerts, hidden alerts, misleading diagnosis context |
| Alert and work-order lifecycle | Integrity and accountability | Unauthorized acknowledgement, resolution, assignment, or work-order changes |
| Database credentials and future API secrets | Confidentiality | Unauthorized database/API access |
| MQTT broker and messages | Publisher authenticity, integrity, availability | Forged telemetry, message flooding, data pollution |
| Dashboard/API availability | Availability | Resource exhaustion or loss of operator visibility |
| Source code, CI workflows, dependencies | Integrity and supply-chain trust | Malicious changes, leaked credentials, compromised builds |
| Simulator ground-truth labels | Separation from model interpretation | Evaluation leakage or misleading operator conclusions |

### Security objectives

1. Keep the default local demo reachable only from the local host.
2. Do not treat CORS, UUIDs, or unguessable identifiers as authentication.
3. Preserve integrity and provenance boundaries between simulator ground truth, sensor-like telemetry, model predictions, and maintenance workflow records.
4. Restrict all state-changing operations to authenticated, authorized actors before any remote deployment.
5. Bound untrusted request sizes, processing time, concurrency, and resource consumption.
6. Keep credentials out of source control, logs, screenshots, and generated reports.
7. Maintain auditable security tests and document residual risk.
8. Never add an API or workflow that commands physical equipment.

## 3. Data flow and trust boundaries

```text
[Developer / local simulator]
          |
          | MQTT publish (local broker; currently anonymous)
          v
[ Mosquitto ] -----> [ Go MQTT consumer ] -----> [ PostgreSQL ]
                           |                          |
                           |                          | stored telemetry,
                           |                          | predictions, work orders
                           v                          |
                     [ Go HTTP API ] <----------------+
                           |
                           | HTTP + SSE
                           v
                    [ React dashboard ]

[Python analytics worker] -- HTTP read telemetry / POST predictions --> [Go API]

[GitHub repository + Actions] -- source, dependencies, build/test --> [developer checkout]
```

Trust boundaries:

- **TB-1 — Host to local infrastructure:** Docker port bindings currently use loopback. This reduces network exposure but does not protect against malicious software already running on the host.
- **TB-2 — MQTT publisher to broker:** The current local broker permits anonymous publishers. Topic matching and schema validation are not publisher authentication.
- **TB-3 — Broker to ingestion process:** The Go consumer parses and validates messages before persistence. A validly shaped forged message can still be accepted.
- **TB-4 — HTTP client to API:** `/api/v1/` routes require bearer authentication and deny-by-default role checks. The operator key authorizes dashboard and workflow operations; the analytics key is limited to machine inventory/telemetry reads and prediction ingestion. CORS remains separate from authorization.
- **TB-5 — API to database:** The API uses parameterized SQL and a database connection string. Database credentials and database network access remain sensitive.
- **TB-6 — Analytics worker to API:** The worker uses a distinct analytics bearer key. The API permits only the worker's required inventory/telemetry reads and prediction submission; it denies alert, diagnosis, SSE, and operator workflow routes.
- **TB-7 — Source and CI supply chain:** Workflow permissions, third-party actions, dependency versions, and repository write access can affect shipped code.

## 4. Current controls observed

The following controls exist in the reviewed implementation. They reduce specific risks but do not replace authentication or deployment controls.

- HTTP API defaults to `127.0.0.1:8080`; Compose publishes PostgreSQL and MQTT ports on `127.0.0.1`.
- CORS allows only the local Vite development and preview origins.
- Prediction JSON bodies are limited to 64 KiB; alert and work-order mutation bodies are limited to 8 KiB. Oversized bodies receive HTTP 413 and unknown JSON fields are rejected.
- API request headers are capped at 16 KiB. `/api/v1/` requests use a bounded per-source-IP token bucket (default 120 requests/minute, burst 30); health/readiness and CORS preflight are exempt. Rate-limited responses return HTTP 429 and `Retry-After`.
- Pagination is bounded and database operations use request-scoped timeouts.
- SQL calls use parameterized arguments.
- Prediction and telemetry writes use stable identities and database uniqueness/idempotency behaviour.
- MQTT events are decoded, validated, and checked against their topic identity before persistence.
- Simulator ground truth is excluded from operator diagnosis context and prediction request payloads.
- The API does not expose physical machine command endpoints.
- CI runs Python tests, Go tests with PostgreSQL, MQTT integration, and a frontend production build.

## 5. Threat register

Likelihood and impact are qualitative ratings for the current local-development deployment. Priority reflects the risk if the system is exposed beyond its intended trusted workstation.

| ID | Threat / abuse case | Likelihood | Impact | Priority | Current state and required treatment |
|---|---|---:|---:|---:|---|
| T-01 | Unauthorized caller reads telemetry, alerts, diagnosis context, and work orders | Medium if exposed | High | High | Distinct operator/analytics bearer keys and route-level permissions now protect `/api/v1/`. Keep keys secret; replace the development key model with a production identity provider before remote exposure. |
| T-02 | Unauthorized caller changes alert or work-order state | Medium if exposed | High | High | Workflow mutations require the operator key; analytics credentials are denied. Actor identity/audit events and production identity management remain outstanding. |
| T-03 | Untrusted caller submits forged predictions | Medium if exposed | High | High | Prediction ingestion requires the analytics key and is denied to the operator role. Protect the analytics secret and add production-grade rotation/identity controls before remote exposure. |
| T-04 | Local process publishes forged or excessive MQTT telemetry | Medium | High | High | Broker allows anonymous access. Add broker authentication/ACLs, message limits, and publisher identity for non-demo deployments. |
| T-05 | API or SSE resource exhaustion | Medium | High | High | A bounded per-source-IP token bucket, 16 KiB header cap, 64 KiB prediction body cap, and 8 KiB workflow body caps are implemented. Concurrent SSE connection caps, proxy-aware client identity, and load/soak validation remain outstanding. |
| T-06 | Cross-site browser requests are mistaken for access control | Medium | High | High | CORS remains restrictive, and bearer authentication/authorization is enforced server-side independently of CORS. Continue to test both controls separately. |
| T-07 | Secrets leak through repository, logs, or developer environment | Medium | High | High | API keys are environment-configured and are not logged; the operator key is deliberately exposed by Vite in the local browser bundle. Keep this local-only, scan commits, and use managed secrets plus rotation for remote deployments. |
| T-08 | Malicious or compromised dependency/action changes application behaviour | Medium | High | High | Dependencies/actions are used in CI. Pin actions to reviewed immutable SHAs, scan dependencies, and review lockfiles/update provenance. |
| T-09 | Forged or replayed telemetry corrupts model training/evaluation | Medium | High | High | Schema/topic validation and event idempotency exist, but publisher authenticity and freshness policy are absent. Authenticate publishers and define replay/retention controls. |
| T-10 | Excessive query ranges or pagination cause database load | Medium | Medium | Medium | Pagination is bounded, but telemetry time-range span is not currently capped. Add maximum range and query budgets. |
| T-11 | Sensitive operational data appears in logs or diagnostic exports | Low–Medium | Medium | Medium | Logs include identifiers and errors. Define redaction and retention before collecting real operator data. |
| T-12 | Dashboard compromise enables actions as the current operator | Medium | High | High | The local dashboard carries a Vite-exposed operator API key, so anyone able to inspect its bundle can act as that operator. Never use this browser-key pattern in a shared or production deployment; adopt per-user sessions and audit attribution. |
| T-13 | Synthetic diagnosis is presented as a verified physical root cause | Medium | High | High | Context marks data simulated and has caveats; grounding evaluation is structural only. Keep provenance visible and prohibit physical claims without verified sources. |
| T-14 | Database volume or backup is lost, stolen, or tampered with | Low–Medium | High | Medium | Local named volume exists; backup/restore procedure is not documented. Add encrypted backups, access controls, and restore verification. |

## 6. Abuse cases and security requirements

### HTTP API

- Requests without a valid bearer key must not read protected machine history, alerts, evidence, diagnosis context, or work orders. `/healthz` and `/readyz` remain intentionally public.
- The operator key may read dashboard data and update alerts/work orders. The analytics key may read only machine inventory/telemetry and submit predictions; it must be denied alert, diagnosis, SSE, and work-order routes.
- Authentication must be enforced in the Go API, not only in the React application, a reverse proxy, or CORS.
- Authorization must be deny-by-default and evaluated for every route and resource.
- Missing, invalid, or malformed credentials must fail closed with HTTP 401; valid credentials without route permission must receive HTTP 403. The current static API keys do not expire and require an operational rotation procedure.
- Request headers and JSON bodies, API request rates, query ranges, execution time, and concurrent streaming limits must be bounded. Header/body and basic per-IP request-rate limits are implemented; telemetry range and concurrent SSE caps remain outstanding.
- Error responses must not disclose credentials, SQL text, stack traces, or internal connection details.
- Cookie-based sessions require CSRF protection and secure cookie attributes. Bearer tokens must not be stored in browser local storage without a documented threat assessment.

### MQTT and telemetry

- Non-demo deployments must require authenticated publishers and broker ACLs that restrict publish/subscribe topics.
- A publisher identity must be attributable to an authorized simulator/producer. Topic and payload machine IDs must continue to match.
- Define maximum payload size, message rate, retained-message policy, and acceptable timestamp/sequence skew.
- Keep MQTT credentials out of source control and logs. Use TLS when the broker crosses a host/network trust boundary.
- Reject malformed messages before persistence and preserve idempotent handling for legitimate retries.

### Database and secrets

- Use a dedicated least-privilege database role for the application; do not use a superuser.
- Store deployment secrets in an approved secret manager or protected environment, not in source files or committed Compose overrides.
- Use TLS for remote database connections and restrict database network access to the application.
- Backups must be access-controlled, encrypted, retained according to a defined policy, and periodically restored in a test environment.

### Dashboard and browser

- Treat dashboard JavaScript as untrusted from the API's perspective.
- Keep CORS as a browser policy only; it must never be the authorization mechanism.
- If cookie authentication is selected, implement CSRF protections for state-changing requests.
- Add a restrictive Content Security Policy and other appropriate browser security headers when the frontend hosting model is established.
- Avoid rendering untrusted telemetry/metadata as HTML.

### CI and supply chain

- Keep GitHub Actions permissions minimal and grant write permissions only to jobs that need them.
- Pin third-party actions to reviewed full commit SHAs and automate dependency update review.
- Run dependency and secret scanning; fail CI on agreed high-severity findings with a documented exception process.
- Do not expose repository secrets to workflows triggered by untrusted fork code.
- Protect the default branch with required CI checks and review rules.

## 7. Prioritized remediation plan

The following order is deliberate; do not expose the API publicly while any critical item remains unresolved.

1. **Production identity and authorization:** The local API-key role matrix is implemented. Replace shared development keys with per-user/service identities, managed rotation/expiry, and actor attribution before remote exposure. Keep health endpoints intentionally minimal.
2. **Transport and deployment boundary:** Preserve loopback defaults; require TLS and network restrictions for remote deployments. Add MQTT credentials and topic ACLs before allowing non-local publishers.
3. **Abuse resistance:** Basic per-source-IP request rate and request/header-size limits are implemented. Add bounded telemetry query ranges, SSE connection limits, and load/soak validation; tune rate policies for deployment topology.
4. **Auditability:** Record authenticated actor/service identity, action, resource, timestamp, and outcome for alert/work-order changes without logging secrets.
5. **Supply-chain controls:** Pin Actions to full SHAs, add dependency and secret scanning, and document vulnerability triage.
6. **Operational resilience:** Add metrics, structured redacted logs, backups, restore drills, and load/soak tests.

## 8. Security acceptance gates for remote exposure

A deployment must not be described as production-ready until all of the following are demonstrated:

- Every non-public API route enforces authentication and deny-by-default authorization.
- Read, operator-write, and analytics-service permissions are tested independently, including cross-role denial tests.
- No default or shared development credentials are accepted in the deployment environment.
- MQTT publishers authenticate; ACLs prevent unauthorized publish/subscribe; transport is encrypted across untrusted networks.
- HTTP, MQTT, database, and SSE resource limits are configured and tested under load.
- Audit records identify the authenticated actor for state changes.
- Secrets and dependencies are scanned in CI; workflow permissions and action pinning are reviewed.
- Backup restoration and recovery procedures are exercised.
- A security regression suite covers unauthenticated access, forbidden roles, malformed credentials, CSRF where applicable, rate limits, and resource limits.
- The deployment boundary, data classification, incident response owner, and residual risks are documented.

## 9. Explicit non-goals and residual risk

- This is a documentation-based architecture review, not a dynamic security test, penetration test, or source-code audit by an independent security assessor.
- The current local configuration is not safe for exposure to a LAN, public internet, shared lab network, or untrusted browser session.
- Loopback binding reduces remote reachability but does not protect against malware or malicious users with access to the same host.
- The current broker's anonymous mode is acceptable only for isolated local development.
- API keys and role checks are implemented, but the Vite-exposed operator key is visible to browser users and the shared-key model lacks user identity, rotation, and auditability. This is not production authentication.
- The system is not connected to physical machinery and must not be represented as safety-rated or suitable for operational control.

## 10. Review evidence

Reviewed implementation and configuration:

- `backend/cmd/ingestor/main.go`: API bind address, HTTP server configuration, database and MQTT environment configuration.
- `backend/internal/api/handler.go`: route registration, CORS policy, health/readiness, query handling, SSE.
- `backend/internal/api/predictions.go`, `alert_workflow.go`, and `work_orders.go`: write endpoints, request validation, and request body limits.
- `backend/internal/mqtt/consumer.go`: MQTT connection/subscription, validation path, persistence and acknowledgement behaviour.
- `backend/internal/storage/store.go` and related storage methods: PostgreSQL connection and parameterized queries.
- `docker-compose.yml`: loopback port bindings and local database defaults.
- `infrastructure/mosquitto/mosquitto.conf`: anonymous local broker configuration.
- `.github/workflows/ci.yml`: current CI jobs and workflow permissions.
- `AGENTS.md`, `README.md`, and `backend/README.md`: project scope and local-only warnings.

This review records the evolving architecture and residual risks. API authentication, route authorization, basic per-source-IP rate limiting, and request-size limits have since been implemented; this document does not represent a penetration test or production security approval.
