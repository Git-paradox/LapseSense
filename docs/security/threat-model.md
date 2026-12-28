# LapseSense Security Review and Threat Model

**Review version:** 1.0  
**Review date:** 2026-12-28  
**Scope:** Current local-development architecture on the `main` branch at the start of this review.  
**Security posture:** Local-development only. This review is not a penetration test, compliance assessment, or production-readiness approval.

## 1. Executive summary

LapseSense is a software-only industrial digital twin. Its current deployment is designed for one developer on a trusted local machine. PostgreSQL and Mosquitto ports are bound to loopback by Docker Compose, and the Go HTTP API binds to `127.0.0.1:8080` by default. The current API has no authentication or authorization. MQTT permits anonymous access in the local broker configuration. The development database uses a documented fallback password. These choices are convenient for a local demo but are not suitable for an untrusted network.

The highest-priority risk is unauthorized access to the HTTP API if the service is exposed beyond the local machine or reached through a compromised local process. An unauthenticated caller can read telemetry, model predictions, diagnosis context and work orders, submit arbitrary syntactically valid predictions for existing machine/run IDs, and change alert/work-order lifecycle state. CORS is not an access-control boundary and does not prevent direct HTTP clients from calling the API.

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
- **TB-4 — HTTP client to API:** API routes currently have no authentication or authorization. CORS only controls browser cross-origin response access; it is not an API firewall.
- **TB-5 — API to database:** The API uses parameterized SQL and a database connection string. Database credentials and database network access remain sensitive.
- **TB-6 — Analytics worker to API:** The worker submits predictions using the same unauthenticated prediction endpoint. The API cannot currently distinguish the trusted worker from another caller.
- **TB-7 — Source and CI supply chain:** Workflow permissions, third-party actions, dependency versions, and repository write access can affect shipped code.

## 4. Current controls observed

The following controls exist in the reviewed implementation. They reduce specific risks but do not replace authentication or deployment controls.

- HTTP API defaults to `127.0.0.1:8080`; Compose publishes PostgreSQL and MQTT ports on `127.0.0.1`.
- CORS allows only the local Vite development and preview origins.
- Prediction and work-order bodies have explicit byte limits and reject unknown JSON fields; alert updates also have a body limit.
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
| T-01 | Unauthenticated caller reads telemetry, alerts, diagnosis context, and work orders | High if exposed | High | Critical | All HTTP routes are unauthenticated. Add authentication and route-level authorization before remote exposure. |
| T-02 | Unauthenticated caller changes alert or work-order state | High if exposed | High | Critical | PATCH and work-order creation endpoints are unauthenticated. Enforce operator roles and record actor identity/audit events. |
| T-03 | Untrusted caller submits forged predictions | High if exposed | High | Critical | Prediction ingestion has no worker identity. Use service credentials/scoped authorization and protect secrets. |
| T-04 | Local process publishes forged or excessive MQTT telemetry | Medium | High | High | Broker allows anonymous access. Add broker authentication/ACLs, message limits, and publisher identity for non-demo deployments. |
| T-05 | API or SSE resource exhaustion | Medium | High | High | No application rate/concurrency limits are present; SSE connections can remain open. Add bounded rate/concurrency controls and load tests. |
| T-06 | Cross-site browser requests are mistaken for access control | Medium | High | High | CORS is restrictive but direct clients bypass it. Authentication and authorization must be independent of CORS. |
| T-07 | Secrets leak through repository, logs, or developer environment | Medium | High | High | Local fallback credentials are documented; environment-based configuration exists. Keep defaults explicitly development-only, scan commits, and avoid logging connection strings/tokens. |
| T-08 | Malicious or compromised dependency/action changes application behaviour | Medium | High | High | Dependencies/actions are used in CI. Pin actions to reviewed immutable SHAs, scan dependencies, and review lockfiles/update provenance. |
| T-09 | Forged or replayed telemetry corrupts model training/evaluation | Medium | High | High | Schema/topic validation and event idempotency exist, but publisher authenticity and freshness policy are absent. Authenticate publishers and define replay/retention controls. |
| T-10 | Excessive query ranges or pagination cause database load | Medium | Medium | Medium | Pagination is bounded, but telemetry time-range span is not currently capped. Add maximum range and query budgets. |
| T-11 | Sensitive operational data appears in logs or diagnostic exports | Low–Medium | Medium | Medium | Logs include identifiers and errors. Define redaction and retention before collecting real operator data. |
| T-12 | Dashboard compromise enables actions as the current operator | Medium if auth added poorly | High | High | Browser is a privileged client for future write operations. Use secure session/token handling, CSRF protection where cookie-based, and server-side role checks. |
| T-13 | Synthetic diagnosis is presented as a verified physical root cause | Medium | High | High | Context marks data simulated and has caveats; grounding evaluation is structural only. Keep provenance visible and prohibit physical claims without verified sources. |
| T-14 | Database volume or backup is lost, stolen, or tampered with | Low–Medium | High | Medium | Local named volume exists; backup/restore procedure is not documented. Add encrypted backups, access controls, and restore verification. |

## 6. Abuse cases and security requirements

### HTTP API

- An unauthenticated client must not read protected machine history, alerts, evidence, diagnosis context, or work orders once authentication is introduced.
- Only a role with explicit write permission may create predictions, update alerts, or create/update work orders. The analytics worker should use a separate service identity with prediction-ingestion permission only.
- Authentication must be enforced in the Go API, not only in the React application, a reverse proxy, or CORS.
- Authorization must be deny-by-default and evaluated for every route and resource.
- Invalid, expired, missing, or malformed credentials must fail closed.
- Request size, query range, execution time, and concurrent streaming limits must be bounded.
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

1. **Authentication and authorization:** Introduce an explicit identity model, protected-route policy, role matrix, and separate least-privilege analytics-worker identity. Keep health endpoints intentionally minimal.
2. **Transport and deployment boundary:** Preserve loopback defaults; require TLS and network restrictions for remote deployments. Add MQTT credentials and topic ACLs before allowing non-local publishers.
3. **Abuse resistance:** Add HTTP request/concurrency limits, bounded telemetry query ranges, SSE connection limits, and rate limits for sensitive writes.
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
- The current API's lack of authentication/authorization is an intentional development limitation, not a temporary control supplied by CORS.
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

This review records the current architecture and establishes requirements for the following authentication, authorization, and abuse-resistance milestones. It does not mark those future controls as implemented.
