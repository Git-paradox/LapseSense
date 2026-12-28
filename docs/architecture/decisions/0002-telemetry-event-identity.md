# ADR 0002: Telemetry event identity and delivery semantics

- Status: Proposed
- Date: 2026-12-28

## Context
The simulator sequence currently starts at one on each process start. MQTT QoS 1 can redeliver messages, and Go sequence tracking is in-memory. This is insufficient for durable deduplication after restarts.

## Proposal
Add schema_version, run_id, and event_id to every event. Use a UUID run ID per simulator process and a stable UUID event ID per emitted event. Keep sequence for ordering within machine_id + run_id. The backend adds ingested_at; the simulator provides event_timestamp.

Use event_id as the durable idempotency key in PostgreSQL. Keep schema_version in the payload and consider a versioned MQTT topic namespace.

## Consequences
Duplicate delivery can be recognized across backend restarts. Sequence resets become explicit. Event time can be distinguished from ingestion delay. Python and Go contract tests must change together.

## Open questions
- UUIDv4 versus UUIDv7 for event IDs.
- Whether the MQTT topic should include schema version. Initial recommendation: payload version plus versioned topic namespace.
