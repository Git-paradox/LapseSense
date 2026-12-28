# Workstream Interfaces and File Ownership

## Shared contracts
- Telemetry envelope: docs/telemetry-schema.md; Phase 1 will add schema version, run ID, and event ID.
- Proposed MQTT namespace: lapsesense/v1/machines/{machine_id}/telemetry. Do not activate until producer and consumer migrate together.
- Go API: add an OpenAPI contract before frontend integration.
- Prediction records are separate from simulator ground truth and include model version and score.

## File ownership
| Area | Owner | Coordination |
|---|---|---|
| simulator/** | Simulation | Contract changes approved centrally |
| backend/internal/mqtt/** | Platform | QA may add tests |
| backend/internal/telemetry/** | Contract/platform | Other teams propose changes via PR |
| backend/internal/storage/** | Data | Platform integrates interfaces |
| migrations/** | Data | QA validates migrations |
| analytics/** | ML/analytics | Data defines persistence contract |
| frontend/** | Frontend | Platform owns API contract |
| .github/workflows/** | QA/DevOps | Shared review required |
| docs/architecture/** | Architecture lead | Teams submit ADR proposals |

## Integration rules
1. Each workstream uses a separate branch.
2. Each branch states the contract it implements.
3. Do not modify another workstream's owned files without coordination.
4. PRs include tests and verification results.
5. Merge only after interface compatibility and CI checks.
6. Keep schema migrations backward-compatible where practical.
