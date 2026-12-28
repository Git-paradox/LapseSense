# ADR 0001: Start with a modular system, not microservices

- Status: Accepted
- Date: 2026-12-28

## Context
LapseSense is an educational flagship project with a small initial codebase and one local deployment target. It needs separation between simulation, ingestion, persistence, analytics, and presentation, but many independently deployed services would add unnecessary operational overhead.

## Decision
Use a modular architecture with a small number of deployable processes:
- Python simulator.
- Go backend, initially combining MQTT ingestion and API responsibilities behind internal package boundaries.
- Python analytics worker when workload justifies a separate process.
- React frontend.
- PostgreSQL and Mosquitto as infrastructure dependencies.

Extract a module into a separate service only when independent scaling, failure isolation, deployment cadence, runtime needs, or security boundaries justify it.

## Consequences
Positive: easier local development, fewer network boundaries, explicit modules, and a path to later extraction.
Trade-offs: Go backend package boundaries must remain clean; extraction later requires deliberate contract and operational work.
