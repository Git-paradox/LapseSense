# LapseSense

**Industrial Digital Twin & Predictive Maintenance Platform**

LapseSense is a software-only industrial monitoring project. It simulates industrial machines, streams telemetry, analyses operating behaviour, detects anomalies, and presents maintenance insights.

The project is being developed incrementally as an educational engineering project. Initial sensor readings and fault scenarios are simulated; they are not measurements from physical equipment.

## Current status

### Milestone 1 — Virtual machine simulator

- Stateful industrial motor simulation.
- Normal, bearing-wear, and overheating scenarios.
- Reproducible sensor values through seeded random generators.
- JSON Lines telemetry output.
- Input validation and automated unit tests.

### Current implementation

- Python virtual machine simulator with normal, bearing-wear, and overheating scenarios.
- MQTT publishing through Paho and local Mosquitto infrastructure.
- Go MQTT consumer, telemetry validation, and in-memory sequence anomaly tracking.
- Unit tests for the simulator, publisher, telemetry validation, and sequence tracking.

### LapseSense 2.0 programme

The flagship roadmap, architecture, workstream ownership, and engineering decisions are documented in [docs/architecture](docs/architecture/README.md). The Go service now persists telemetry in PostgreSQL and exposes read-only machine and history APIs. The React + TypeScript operator dashboard is being delivered incrementally; see [frontend/README.md](frontend/README.md) for local setup and current scope.

## Architecture (target)

```text
Python machine simulator
        |
        | MQTT telemetry
        v
   Mosquitto broker
        |
        v
 Go ingestion / API service
        |
        +------> PostgreSQL
        |
        +------> WebSocket updates
        |
        v
 Python analytics service
        |
        v
 React + TypeScript dashboard
```

We begin with a modular architecture rather than premature microservices. Components will be separated when their responsibilities and interfaces are established.

## Repository layout

```text
LapseSense/
├── simulator/
│   ├── src/lapsesense_sim/
│   │   ├── __init__.py
│   │   ├── __main__.py
│   │   └── machine.py
│   └── tests/
│       └── test_machine.py
├── docs/
│   └── telemetry-schema.md
├── .gitignore
└── README.md
```

The Python package is named `lapsesense_sim`, matching the LapseSense project. The simulator is packaged independently so it can be installed in editable mode during development.

## Requirements

- Python 3.10+
- Docker Desktop with Docker Compose
- MQTT extra: Paho MQTT 2.x (installed by the optional dependency group)

## Run the simulator

From the repository root:

```bash
python -m pip install -e simulator
python -m lapsesense_sim --count 10
```

On Windows PowerShell, run the same commands from the repository root:

```powershell
python -m pip install -e .\simulator
python -m lapsesense_sim --count 10
```

### Fault scenarios

```powershell
python -m lapsesense_sim --fault normal --count 30
python -m lapsesense_sim --fault bearing_wear --count 30
python -m lapsesense_sim --fault overheating --count 30
```

For reproducible output:

```powershell
python -m lapsesense_sim --seed 42 --count 10
```

### Simulate a virtual fleet

Run five independent machines for 30 readings each:

```powershell
python -m lapsesense_sim --machine-count 5 --machine-id-prefix MOTOR --fault bearing_wear --seed 42 --count 30
```

The simulator emits one event per machine on each simulation step. Each machine has independent sensor state, run ID, event IDs, and sequence counter. The seed makes each machine's sensor stream reproducible. With MQTT transport, each machine publishes to its own versioned topic. `--topic` is intentionally restricted to single-machine runs.

Options:

- `--machine-id`: machine identifier for a single-machine run (default: `MACHINE-001`)
- `--machine-count`: number of virtual machines (1–100; default: `1`)
- `--machine-id-prefix`: prefix for generated fleet IDs when `--machine-count` is greater than 1 (default: `MACHINE`)
- `--fault`: `normal`, `bearing_wear`, or `overheating`
- `--count`: number of readings; zero runs continuously
- `--interval`: seconds between readings (default: 1.0)
- `--seed`: optional random seed


## MQTT streaming (Milestone 2)

The simulator can publish the same telemetry events to a local Mosquitto broker. Standard output remains the default transport.

### 1. Install MQTT support

From the repository root in PowerShell:

```powershell
cd simulator
python -m pip install -e ".[mqtt]"
cd ..
```

### 2. Start Mosquitto

From the repository root:

```powershell
docker compose up -d
docker compose ps
```

The broker listens on port 1883, bound to localhost only. Anonymous access is enabled for local development; do not expose this configuration to an untrusted network.

### 3. Subscribe to telemetry

Open a second PowerShell window:

```powershell
docker exec -it lapsesense-mosquitto mosquitto_sub -h 127.0.0.1 -p 1883 -t "lapsesense/#" -v
```

### 4. Publish from the simulator

In the first PowerShell window:

```powershell
python -m lapsesense_sim --transport mqtt --fault bearing_wear --count 30
```

You should see telemetry JSON arrive in the subscriber window.

### MQTT defaults

- Broker: `127.0.0.1:1883`
- Topic: `lapsesense/machines/telemetry`
- QoS: `1`
- Client ID: `lapsesense-simulator`

Override them with `--broker-host`, `--broker-port`, `--topic`, `--client-id`, and `--qos`.

### Stop the broker

```powershell
docker compose down
```

Persistent broker data is stored in a Docker volume and is not removed by this command. Use `docker compose down -v` only if you intentionally want to delete that local broker data.

## Run tests

From the repository root:

```powershell
python -m unittest discover -s simulator/tests -v
```


## Go ingestion service

The first Go backend component subscribes to MQTT telemetry, validates the JSON event, and reports accepted readings. It also tracks per-machine sequence numbers in memory to identify duplicates, out-of-order events, and gaps.

From the repository root in PowerShell:

```powershell
cd backend
go mod tidy
go test ./...
go run ./cmd/ingestor
```

The service defaults to broker `tcp://127.0.0.1:1883` and topic `lapsesense/#`. Configure it with `MQTT_BROKER_URL`, `MQTT_TOPIC`, and `MQTT_CLIENT_ID`.

At this stage the Go service validates and logs telemetry; it does not persist data. Sequence tracking is in-memory and resets on restart. PostgreSQL persistence and durable duplicate handling are planned for a later milestone.

## Telemetry contract

Each output line is one JSON telemetry event. See [docs/telemetry-schema.md](docs/telemetry-schema.md).

A key modelling distinction: the `fault` field is simulation ground truth. A future anomaly detector must produce its own prediction independently. We will use this distinction to evaluate detection performance and false positives.

## Scope and limitations

- This project currently generates simulated data only.
- Thresholds and dynamics are illustrative modelling assumptions, not industrial safety limits.
- No physical motor, sensor, or controller has been tested.
- Predictive maintenance claims will be evaluated against controlled simulated scenarios before being presented as model performance.

## Development principles

- Keep interfaces explicit and versioned.
- Test behaviour, not just whether code runs.
- Preserve reproducibility for simulation and model evaluation.
- Separate injected ground truth from model predictions.
- Document assumptions and limitations honestly.


## Development and contribution

Read [AGENTS.md](AGENTS.md) for repository engineering conventions and [the roadmap](docs/architecture/roadmap.md) for milestone acceptance criteria. Work on feature branches and submit pull requests; do not push directly to main. CI runs the Python and Go test suites.
