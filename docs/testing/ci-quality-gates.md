# CI quality gates and dependency monitoring

LapseSense CI runs functional tests and build checks alongside static analysis and known-vulnerability scans. These checks are intended to catch regressions and disclosed dependency vulnerabilities before a change is merged; they do not prove the software is secure.

## Pull request and push checks

The workflow includes:

- Python simulator and benchmark unit tests, plus the deterministic model-evaluation smoke test.
- `pip-audit --strict` against a `pip freeze` snapshot of the CI environment; the local editable project entry is excluded because it is not a published PyPI distribution, while the resolved third-party dependencies are audited at their installed versions.
- Go 1.26.12 toolchain, `go vet ./...`, race-enabled tests, formatting validation, and `govulncheck ./...` against the backend module. The backend's Go standard library and vulnerable dependencies are upgraded to patched releases as part of this gate.
- Frontend TypeScript/Vite production build and `npm audit --audit-level=high`.
- MQTT-to-Go integration smoke test, PostgreSQL integration tests, Compose validation, Prometheus configuration validation, Grafana dashboard JSON validation, and Windows PowerShell launcher parsing.

A dependency scan failure is a merge blocker. Review the exact advisory, affected dependency path, and fixed version before updating. Do not suppress an advisory merely to make CI green. If a dependency has no available fix, document the exposure and mitigation and make an explicit project decision before proceeding.

## Automated dependency update proposals

Dependabot checks these ecosystems weekly:

- Go modules in `backend/`
- Python packages in `simulator/`
- npm packages in `frontend/`
- GitHub Actions in `.github/workflows/`

Dependabot pull requests are proposals, not automatic upgrades. Review release notes and breaking changes, run the complete required CI suite, and merge only when all required checks pass on the latest commit.

## Scope and limitations

- `pip-audit`, `govulncheck`, and `npm audit` detect known published advisories; they do not find all vulnerabilities or prove that code is safe.
- `govulncheck` considers vulnerable symbols reachable from the analysed Go code, but cannot establish exploitability in the deployed environment.
- The frontend currently declares semver ranges in `package.json` and does not commit an npm lockfile. CI's `npm install` resolves the dependency tree at run time, so repeatability is weaker than a lockfile-based `npm ci` workflow. A committed lockfile is a separate follow-up improvement.
- The project does not yet have a full SBOM publication, signed build provenance, secret scanning policy, or container image vulnerability gate.
- Passing these checks is not a production security certification. The service remains a local-development/demo system; see [the security threat model](../security/threat-model.md).
