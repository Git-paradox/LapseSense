# LapseSense operator dashboard

React + TypeScript + Vite frontend for the local LapseSense Go API.

## Requirements

- Node.js 20+
- npm 10+
- Go API and PostgreSQL running locally

## Start the backend

From the repository root, start PostgreSQL and Mosquitto, apply the migration if this is a fresh database, and run the Go ingestor as described in [backend/README.md](../backend/README.md).

## Start the dashboard

From the repository root:

```bash
cd frontend
npm install
npm run dev
```

Open http://127.0.0.1:5173. The dashboard calls the API at
`http://127.0.0.1:8080` by default. Override it by creating a local
`.env.local` file:

```env
VITE_API_BASE_URL=http://127.0.0.1:8080
VITE_OPERATOR_API_KEY=your_operator_key_here
```

Set `VITE_OPERATOR_API_KEY` to the same value as the backend `OPERATOR_API_KEY`. Vite embeds this value in the browser bundle, so it is visible to dashboard users; this is acceptable only for the localhost development setup. Never use a Vite-exposed key as a production secret. The Go API allows browser requests from localhost and 127.0.0.1 on Vite's development port 5173 and preview port 4173. All API calls, including the live telemetry stream, send the bearer credential.

## Current dashboard scope

- Factory machine registry with server-side case-insensitive ID search and page navigation.
- Machine detail view with latest stored sensor values.
- Four independently scaled sensor trend charts for temperature, vibration, motor speed, and load, with selectable 1-hour, 6-hour, 24-hour, and 7-day history windows (up to 500 records per query).
- Fault timeline based on simulator ground-truth labels in the selected time window.
- Recent telemetry table and simulator ground-truth fault labels.
- Model-generated anomaly alert inbox with server-side machine, severity, and lifecycle filters, page navigation, score/threshold details, and 30-second refresh.
- One durable maintenance work order per anomaly alert, with priority, description, technician assignment, and open/in-progress/completed/cancelled lifecycle controls.
- Loading, connection error, retry, empty, and no-match states.
- Machine registry refresh every 15 seconds.
- Per-machine Server-Sent Events stream updates telemetry as it is persisted.

Machine inventory, telemetry history, anomaly alerts, and maintenance work orders support bounded server-side pagination with total-result metadata. Machine search and alert/work-order filters are applied in PostgreSQL before pagination. The historical chart refreshes when a range is selected; new persisted events are appended to the detail metrics, table, and fault timeline through SSE. Fault labels shown are simulator ground truth, not model
predictions.
