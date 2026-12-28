# LapseSense Repository Instructions

## Product
LapseSense is a software-only industrial digital twin and predictive-maintenance platform. Initial machine data is synthetic. Never describe simulated results as measurements from physical equipment.

## Architecture principles
- Prefer a modular system with explicit package boundaries before introducing extra deployable services.
- MQTT carries versioned JSON telemetry.
- Go owns ingestion, API orchestration, and persistence boundaries.
- Python owns simulation and analytics.
- PostgreSQL is the durable source of truth.
- React + TypeScript owns the operator dashboard.
- Docker Compose provides local infrastructure.

## Engineering rules
1. Inspect relevant files and existing changes before editing.
2. Preserve user changes; never overwrite uncommitted work.
3. Do not push directly to main. Use focused branches and pull requests.
4. Define or update contracts before changing producer/consumer behaviour.
5. Add tests for new behaviour and regression tests for bugs.
6. Run relevant tests and report exact commands/results.
7. Never claim tests, builds, benchmarks, or deployments passed unless executed.
8. Validate external input, handle errors explicitly, and avoid logging secrets.
9. Keep configuration outside source code and provide safe local defaults.
10. Update documentation and examples when interfaces change.
11. Avoid speculative dependencies and unnecessary microservices.
12. Keep commits focused and explain breaking changes.

## Learning requirements
The owner is learning software engineering. For substantial changes, explain new files, important abstractions, data flow, trade-offs, and verification steps. Keep explanations balanced and practical.

## Definition of done
- Implementation matches an agreed task.
- Tests cover normal, boundary, and failure paths where relevant.
- Formatting/linting and tests are run where available.
- API/schema/documentation are consistent.
- Limitations and unverified behaviour are stated honestly.
