# PostgreSQL backup and recovery

LapseSense stores telemetry and application state in the Compose PostgreSQL service. The scripts in this guide create and restore PostgreSQL custom-format archives. They do not back up MQTT messages currently in flight, Grafana dashboards (which are provisioned from files), or Prometheus time-series data.

## Create a backup (Windows PowerShell)

Run from the repository root while the Compose PostgreSQL service is running:

```powershell
.\scripts\backup-database.ps1
```

The script writes a timestamped `.dump` file under `backups\` and validates the archive with `pg_restore --list`. Choose another destination if needed:

```powershell
.\scripts\backup-database.ps1 -OutputDirectory D:\LapseSenseBackups
```

Treat backup files as sensitive: they contain machine telemetry and potentially operational records. Keep them outside Git, restrict access, and copy them to separate storage for protection against host loss. Do not commit backup archives.

## Restore (destructive)

1. Stop the simulator and application writers. Keep PostgreSQL running.
2. Confirm the target database and selected backup file.
3. Restore with PowerShell's confirmation prompt:

```powershell
.\scripts\restore-database.ps1 -BackupFile .\backups\lapsesense-YYYYMMDD-HHMMSS.dump
```

The restore script validates the archive before invoking `pg_restore --clean --if-exists`. This replaces matching objects in the target database; it is destructive. Review the target carefully and retain a separate pre-restore backup. Use `-WhatIf` to preview the target without changing it.

4. Check service logs and verify the dashboard can read machine history.
5. Restart the simulator only after validating the restored state.

The restore command does not create a database or change database credentials. The target database must already exist and be reachable using the Compose PostgreSQL user.

## Recovery drill

A backup is not proven until it has been restored. Periodically perform a drill against a disposable local database or isolated Compose environment:

- Create an archive and record its file size and timestamp.
- Validate it with `pg_restore --list`.
- Restore it into an isolated database using the same PostgreSQL major version.
- Compare expected machine and telemetry row counts.
- Confirm the API can query restored records.
- Record the duration and any errors.

Do not test recovery by overwriting the only copy of the live demo database.

## Scope and limitations

- PostgreSQL custom-format archives support selective and parallel restore.
- The scripts assume the Compose service is named `postgres` and the database/user default to `lapsesense`.
- The default backup directory is ignored by Git.
- These scripts do not implement automatic scheduling, off-site replication, encryption at rest, or a production disaster-recovery service-level objective.
