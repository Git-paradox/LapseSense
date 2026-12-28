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

### Planned milestones

1. MQTT publishing and Mosquitto infrastructure.
2. Go ingestion service and telemetry validation.
3. PostgreSQL persistence and schema migrations.
4. Python signal processing and feature extraction.
5. Anomaly detection and model evaluation.
6. React + TypeScript monitoring dashboard.
7. Containerised deployment, CI, and documentation.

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
│   ├── src/forgesense_sim/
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

The Python package directory retains the import name `forgesense_sim` temporarily to avoid unnecessary churn in the first implementation. The product and repository are named **LapseSense**. We can rename the internal package in a dedicated refactor.

## Requirements

- Python 3.10+
- No third-party Python dependencies for the current simulator milestone

## Run the simulator

From the repository root:

```bash
python simulator/src -m
```

The recommended invocation is:

```bash
PYTHONPATH=simulator/src python -m forgesense_sim --count 10
```

On Windows PowerShell:

```powershell
$env:PYTHONPATH = "simulator/src"
python -m forgesense_sim --count 10
```

### Fault scenarios

```powershell
python -m forgesense_sim --fault normal --count 30
python -m forgesense_sim --fault bearing_wear --count 30
python -m forgesense_sim --fault overheating --count 30
```

For reproducible output:

```powershell
python -m forgesense_sim --seed 42 --count 10
```

Options:

- `--machine-id`: machine identifier (default: `MACHINE-001`)
- `--fault`: `normal`, `bearing_wear`, or `overheating`
- `--count`: number of readings; zero runs continuously
- `--interval`: seconds between readings (default: 1.0)
- `--seed`: optional random seed

## Run tests

From the repository root:

```powershell
python -m unittest discover -s simulator/tests -v
```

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
