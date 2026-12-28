# LapseSense 2.0 Architecture

## Product goal
LapseSense is a portfolio-grade, software-only industrial digital twin and predictive-maintenance platform. It models a virtual factory, ingests machine telemetry, stores time-series history, detects abnormal behaviour, and presents explainable maintenance insights.

The first release is a single-user local development platform. Multi-tenant SaaS, high availability, and real industrial safety use are out of scope until validated needs exist.

## Architectural approach
Use a modular system with a small number of deployable processes, not microservices for their own sake. Each boundary needs a clear owner, contract, operational reason, and test strategy.

## Target logical architecture
- Python simulator generates versioned telemetry.
- Mosquitto transports telemetry over MQTT.
- Go backend validates, ingests, persists, and exposes API/WebSocket interfaces.
- PostgreSQL stores durable telemetry, machine metadata, alerts, and predictions.
- Python analytics extracts features, scores anomalies, and evaluates models.
- React + TypeScript provides the operator dashboard.
- Observability covers logs, health, metrics, and traces.

This is a target architecture, not a claim that every component exists today.

## Component responsibilities
| Component | Responsibility | Current state |
|---|---|---|
| Python simulator | Reproducible multi-machine telemetry and controlled fault scenarios | Deterministic multi-machine CLI fleet exists |
| Mosquitto | Decouple publishers and consumers | Local Docker Compose broker exists |
| Go backend | Validate events, track sequence anomalies, expose API and persistence boundaries | Initial MQTT consumer and validation exist |
| PostgreSQL | Durable event history, machine registry, predictions, maintenance records | Planned |
| Python analytics | Signal features, anomaly scores, model evaluation | Planned |
| React dashboard | Factory overview, machine detail, trends, alerts | Planned |
| Observability | Structured logs, health checks, metrics, traces | Planned |

## Data flow
1. Simulator emits a telemetry event with machine ID, event timestamp, sequence, operating state, sensor readings, and simulator ground truth.
2. Simulator publishes to MQTT.
3. Go consumer validates the envelope and sensor values.
4. Backend persists the event before acknowledging successful processing; this guarantee will be designed in the database phase.
5. Analytics consumes readings and emits a separate prediction record.
6. API serves machine state, history, alerts, and predictions to the dashboard.

## Contract rules
- Telemetry schema is versioned. Breaking changes require coordinated producer/consumer updates.
- Simulator ground truth is not an ML prediction. Predictions are stored separately with model version, score, and evaluation metadata.
- Event time and ingestion time are distinct.
- MQTT QoS 1 is at-least-once; consumers must be idempotent.
- Sequence numbers are scoped to a machine and simulator run. A run identifier is needed across restarts.
- Units are explicit in field names and documentation.

## Quality attributes
- Reproducibility through fixed seeds and deterministic fixtures.
- Reliability through bounded retries, explicit errors, and idempotent writes.
- Observability through structured logs and measurable ingest lag/error rates.
- Security through localhost-only development bindings, no committed deployment secrets, and required authentication, authorization, TLS, and broker ACLs before network exposure. See the [security threat model](../security/threat-model.md).
- Maintainability through explicit interfaces, contract tests, and ADRs.
- Explainability through prediction score, model version, and supporting features.

## Deployment strategy
Use Docker Compose for infrastructure dependencies. Run application services natively during early development for fast iteration. Containerize application services once configuration and health contracts stabilize.

## Non-goals for the first flagship release
- Connecting to real industrial control systems.
- Sending commands to physical machinery.
- Claiming safety certification or real-world predictive accuracy.
- Premature Kubernetes deployment.
- Premature microservice decomposition.
