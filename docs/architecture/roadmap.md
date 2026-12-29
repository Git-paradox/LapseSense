# LapseSense 2.0 Engineering Roadmap

Milestones are complete only when acceptance criteria are met and implementation has been tested.

## Phase 0 — Programme foundation
- [x] Confirm flagship ambition, hybrid execution, balanced learning.
- [x] Inspect existing repository and service boundaries.
- [x] Add repository-wide agent instructions.
- [x] Record target architecture and decisions.
- [x] Add CI for Python and Go.
- [x] Establish issue/PR workflow and ownership.

## Phase 1 — Reliable telemetry foundation
Goal: make simulator → MQTT → Go reliable and contract-driven.
- Add schema version and simulator run ID.
- Publish to machine-specific topics.
- Add strict payload validation and payload-size limits.
- Define duplicate and out-of-order semantics.
- Add integration tests using Mosquitto in CI.
- Improve reconnect/subscription lifecycle and graceful shutdown.
- Add structured logs and health/readiness endpoints.
- Prove Python and Go agree on the contract.
Exit: CI starts Mosquitto, publishes simulator events, consumes them in Go, and tests malformed and duplicate messages.

## Phase 2 — Durable data platform
Goal: persist telemetry and expose reliable history queries.
- Add PostgreSQL to Compose.
- Define migrations and indexes.
- Store machine registry, telemetry, simulator runs, and ingestion metadata.
- Implement idempotency with a stable event identity.
- [x] Add machine inventory and time-range telemetry query endpoints.
- [x] Add database integration and migration tests for history queries.
- [x] Add liveness and database-readiness endpoints.
Exit: backend restart does not lose accepted events; duplicate delivery creates no duplicate rows; API history matches stored events.

## Phase 3 — Virtual factory simulator
Goal: expand from one motor to a configurable virtual factory.
- [x] Define machine profiles and operating modes, including deterministic warm-up, running, idle, and shutdown schedules.
- [x] Support multiple independent machines and run IDs through deterministic fleet configuration.
- [x] Add normal load cycles, warm-up, idle, shutdown, and fault progression.
- [x] Add controlled fault injection with documented parameters.
- [x] Support simulation speed and deterministic replay.
- [x] Generate labelled datasets.
Exit: multiple machines run reproducibly and export ground-truth datasets.

## Phase 4 — Analytics and predictive maintenance
Goal: build measurable, explainable analytics.
- [x] Extract rolling statistics, RMS, variance, and trends from leakage-separated telemetry windows.
- [x] Extract vibration frequency features (dominant frequency, spectral centroid, and energy) with an explicit sample rate.
- [x] Establish statistical baselines before ML.
- [x] Add an Isolation Forest reference detector with run-level leakage-safe splitting.
- [x] Use leakage-safe splits for classification.
- [x] Report precision, recall, F1, false-alarm rate, and detection delay using held-out runs.
- [x] Version models and attach JSON-safe training/configuration metadata to every prediction.
- [x] Provide per-feature baseline z-scores and Isolation Forest perturbation explanations, with caveats.
- [x] Exit: reproducible held-out evaluation report with baselines and limitations (JSON runner, validation-only threshold selection, held-out test metrics, and CI smoke test).

## Phase 5 — Operator dashboard
Goal: build a coherent monitoring experience.
- [x] Bootstrap React + TypeScript + Vite frontend and add production build to CI.
- [x] Add factory overview and machine detail views backed by the existing Go read APIs.
- [x] Add historical temperature trend, recent telemetry table, and machine ID filtering.
- [x] Add loading, connection error, retry, empty, and no-match states.
- [x] Allow only local dashboard origins through the Go API CORS policy.
- [x] Add per-machine Server-Sent Events for newly persisted telemetry, with keep-alives and disconnect cleanup.
- [x] Add 1-hour, 6-hour, 24-hour, and 7-day history range controls and a simulator fault timeline.
- [x] Add independently scaled temperature, vibration, motor-speed, and load trend charts with shared history windows.
- [x] Add a read-only dashboard alert inbox with machine/severity filters and model score context.
- [x] Add durable alert acknowledgement, assignment, resolution, and reopen controls.
- [x] Add durable maintenance work orders linked one-to-one to anomaly alerts, with priority, technician assignment, and lifecycle tracking.
- [x] Add PostgreSQL-backed machine search, telemetry/alert/work-order filters, and bounded offset pagination with total counts and dashboard page controls.
Exit: user can monitor a running factory, inspect history, and track an alert.

## Phase 6 — AI maintenance assistant
Goal: provide grounded diagnostic assistance.
- [x] Define a versioned prediction ingestion contract and persist model outputs with model metadata and feature explanations.
- [x] Expose a read-only alert feed containing anomalous predictions, filtered by machine and bounded result count.
- [x] Connect a persisted-telemetry analytics worker to prediction ingestion with run-grouped training/validation/held-out splits and deterministic idempotent prediction IDs.
- [x] Add evidence and time windows for every diagnosis using actual telemetry, model outputs, alerts, and maintenance history.
- [x] Separate simulated facts from generated interpretation in a versioned diagnosis-context API, with provenance labels and model caveats.
- Never issue physical machine commands.
- [x] Add deterministic diagnosis-response grounding evaluation for unsupported/prohibited claims, source provenance, and stale context (structural checks; semantic entailment remains a documented limitation).
Exit: summaries cite source events and do not invent measurements.

## Phase 7 — Production engineering and portfolio release
- [x] Complete architecture-based security review and threat model; document assets, trust boundaries, abuse cases, current controls, residual risks, and ordered remediation gates.
- [x] Add API key authentication and role-based authorization: operator reads/workflow writes and analytics-scoped telemetry reads and prediction ingestion; require credentials at startup.
- [x] Rate and input-size limits: configurable per-source-IP token bucket, bounded client tracking, 16 KiB request headers, 64 KiB prediction bodies, and 8 KiB alert/work-order mutation bodies with HTTP 413 responses.
- [x] Backend observability foundation: JSON structured request logs, server-generated request IDs, and Prometheus-compatible HTTP request counters/duration endpoint.
- [x] Provision Prometheus scraping and persistent local metrics, plus a Grafana HTTP observability dashboard.
- [x] Add OpenTelemetry HTTP, PostgreSQL, and MQTT persistence spans exported via OTLP to local Jaeger, with trace IDs correlated in structured request logs.
- [ ] Load and soak tests (repeatable MQTT/API benchmark, CI smoke coverage, and runbook added; local baseline and sustained soak execution pending).
- [x] One-command local demo launcher: automated credentials, migrations, Compose startup/readiness, dashboard configuration, simulator startup, and safe shutdown (Windows PowerShell first).
- CI quality gates and dependency scanning.
- Reproducible deployment and backup/restore documentation.
- Demo scenario, screenshots, and technical write-up.
Exit: clean checkout starts with documented commands; CI passes; limitations are disclosed.

## Workstream ownership
| Workstream | Owns | Coordinates with |
|---|---|---|
| Platform/backend | Go consumer, API, lifecycle, auth | Data, frontend, QA |
| Data engineering | Schema, migrations, persistence, queries | Backend, analytics |
| Simulation | Machine models, scenarios, labels, replay | Contract, analytics |
| ML/analytics | Features, models, evaluation, predictions | Simulation, data, frontend |
| Frontend | UX, charts, alerts, API integration | Backend, QA |
| QA/DevOps | CI, integration tests, Compose, observability | All |

Parallel work requires clear contracts and file ownership. Shared files have one designated owner.
