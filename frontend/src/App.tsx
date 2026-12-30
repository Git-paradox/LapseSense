import { useCallback, useEffect, useState } from "react";
import { API_BASE, getAlertsPage, getMachinesPage, getTelemetry, subscribeTelemetry, updateAlert, createWorkOrder as createWorkOrderRequest, getWorkOrdersPage, updateWorkOrder as updateWorkOrderRequest, type Alert, type Machine, type Telemetry, type WorkOrder, type PageMeta } from "./api";

function formatTime(value: string): string {
  if (!value || value.startsWith("0001-")) return "No events yet";
  return new Date(value).toLocaleString();
}

function machineFreshness(value: string): { label: string; className: string } {
  if (!value || value.startsWith("0001-")) return { label: "No telemetry", className: "freshness-unknown" };
  const age = Date.now() - new Date(value).getTime();
  if (!Number.isFinite(age) || age < -60000) return { label: "Unknown", className: "freshness-unknown" };
  if (age <= 45000) return { label: "Live", className: "freshness-live" };
  if (age <= 5 * 60 * 1000) return { label: "Delayed", className: "freshness-delayed" };
  return { label: "Offline", className: "freshness-offline" };
}

function Metric({ label, value, unit }: { label: string; value: string | number; unit?: string }) {
  return <div className="metric"><span>{label}</span><strong>{value}<small>{unit}</small></strong></div>;
}

type SensorKey = keyof Telemetry["sensors"];

const sensorCharts: { key: SensorKey; label: string; unit: string; digits: number; className: string }[] = [
  { key: "temperature_c", label: "Temperature", unit: "°C", digits: 1, className: "sensor-temperature" },
  { key: "vibration_mm_s", label: "Vibration", unit: "mm/s", digits: 2, className: "sensor-vibration" },
  { key: "rpm", label: "Motor speed", unit: "RPM", digits: 0, className: "sensor-rpm" },
  { key: "load_percent", label: "Load", unit: "%", digits: 1, className: "sensor-load" },
];

function SensorTrendChart({ events, sensor }: { events: Telemetry[]; sensor: typeof sensorCharts[number] }) {
  const values = [...events].reverse().map((event) => event.sensors[sensor.key]);
  if (values.length < 2) {
    return <article className="sensor-chart"><div className="sensor-chart-heading"><strong>{sensor.label}</strong><span>{sensor.unit}</span></div><div className="chart-empty">Not enough telemetry to draw a trend yet.</div></article>;
  }
  const min = Math.min(...values);
  const max = Math.max(...values);
  const range = max - min || Math.max(Math.abs(max) * 0.05, 1);
  const lower = min - (max === min ? range * 0.5 : range * 0.08);
  const upper = max + (max === min ? range * 0.5 : range * 0.08);
  const coords = values.map((value, index) => {
    const x = 12 + (index / (values.length - 1)) * 676;
    const y = 146 - ((value - lower) / (upper - lower)) * 116;
    return `${x},${y}`;
  }).join(" ");
  const latest = values[values.length - 1];
  return (
    <article className={`sensor-chart ${sensor.className}`}>
      <div className="sensor-chart-heading"><div><strong>{sensor.label}</strong><span>{sensor.unit}</span></div><div className="sensor-chart-current"><strong>{latest.toFixed(sensor.digits)}</strong><small>latest</small></div></div>
      <div className="sensor-chart-range"><span>{min.toFixed(sensor.digits)} min</span><span>{max.toFixed(sensor.digits)} max</span></div>
      <svg viewBox="0 0 700 165" role="img" aria-label={`${sensor.label} trend over ${values.length} telemetry events`}>
        {[30, 70, 110, 150].map((y) => <line key={y} x1="12" x2="688" y1={y} y2={y} className="grid-line" />)}
        <polyline points={coords} className="sensor-trend-line" />
      </svg>
      <div className="chart-foot"><span>Older</span><span>Latest</span></div>
    </article>
  );
}

function SensorTrendGrid({ events }: { events: Telemetry[] }) {
  return <section className="sensor-chart-grid" aria-label="Multi-sensor telemetry trends">
    {sensorCharts.map((sensor) => <SensorTrendChart key={sensor.key} events={events} sensor={sensor} />)}
  </section>;
}

export default function App() {
  const [machines, setMachines] = useState<Machine[]>([]);
  const [machinePage, setMachinePage] = useState(1);
  const [machineMeta, setMachineMeta] = useState<PageMeta>({ count: 0, limit: 50, offset: 0, page: 1, total: 0, total_pages: 0 });
  const [selectedId, setSelectedId] = useState("");
  const [events, setEvents] = useState<Telemetry[]>([]);
  const [loading, setLoading] = useState(true);
  const [detailLoading, setDetailLoading] = useState(false);
  const [error, setError] = useState("");
  const [detailError, setDetailError] = useState("");
  const [query, setQuery] = useState("");
  const [range, setRange] = useState("24h");
  const [streamConnected, setStreamConnected] = useState(false);
  const [view, setView] = useState<"factory" | "alerts">("factory");
  const [alerts, setAlerts] = useState<Alert[]>([]);
  const [alertPage, setAlertPage] = useState(1);
  const [alertMeta, setAlertMeta] = useState<PageMeta>({ count: 0, limit: 100, offset: 0, page: 1, total: 0, total_pages: 0 });
  const [workOrders, setWorkOrders] = useState<WorkOrder[]>([]);
  const [workOrderAssigneeDrafts, setWorkOrderAssigneeDrafts] = useState<Record<string, string>>({});
  const [savingWorkOrder, setSavingWorkOrder] = useState("");
  const [alertsLoading, setAlertsLoading] = useState(false);
  const [alertsError, setAlertsError] = useState("");
  const [severityFilter, setSeverityFilter] = useState("all");
  const [alertMachineFilter, setAlertMachineFilter] = useState("");
  const [alertStatusFilter, setAlertStatusFilter] = useState("active");
  const [assigneeDrafts, setAssigneeDrafts] = useState<Record<string, string>>({});
  const [savingAlert, setSavingAlert] = useState("");

  const refresh = useCallback(async (signal?: AbortSignal) => {
    try {
      setError("");
      const result = await getMachinesPage(query, machinePage, 50, signal);
      setMachines(result.data);
      setMachineMeta(result.meta);
      setSelectedId((current) => current && result.data.some((machine) => machine.machine_id === current)
        ? current : result.data[0]?.machine_id ?? "");
    } catch (cause) {
      if (!(cause instanceof DOMException && cause.name === "AbortError")) {
        setError(cause instanceof Error ? cause.message : "Unable to load machines.");
      }
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }, [query, machinePage]);

  useEffect(() => {
    const controller = new AbortController();
    void refresh(controller.signal);
    const timer = window.setInterval(() => void refresh(controller.signal), 15000);
    return () => { controller.abort(); window.clearInterval(timer); };
  }, [refresh]);

  useEffect(() => {
    if (!selectedId) { setEvents([]); return; }
    const controller = new AbortController();
    setDetailLoading(true);
    setDetailError("");
    const end = new Date();
    const durationMs = range === "1h" ? 60 * 60 * 1000
      : range === "6h" ? 6 * 60 * 60 * 1000
      : range === "7d" ? 7 * 24 * 60 * 60 * 1000
      : 24 * 60 * 60 * 1000;
    const start = new Date(end.getTime() - durationMs);
    getTelemetry(selectedId, start.toISOString(), end.toISOString(), controller.signal)
      .then(setEvents)
      .catch((cause: unknown) => {
        if (!(cause instanceof DOMException && cause.name === "AbortError")) {
          setDetailError(cause instanceof Error ? cause.message : "Unable to load telemetry.");
        }
      })
      .finally(() => { if (!controller.signal.aborted) setDetailLoading(false); });
    return () => controller.abort();
  }, [selectedId, range]);

  useEffect(() => {
    if (!selectedId) { setStreamConnected(false); return; }
    return subscribeTelemetry(selectedId, (event) => {
      setEvents((current) => current.some((item) => item.event_id === event.event_id)
        ? current : [event, ...current].slice(0, 500));
      setMachines((current) => current.map((machine) => machine.machine_id === event.machine_id
        ? { ...machine, last_seen_at: event.timestamp, event_count: machine.event_count + 1 } : machine));
    }, setStreamConnected);
  }, [selectedId]);

  useEffect(() => {
    if (view !== "alerts") return;
    const controller = new AbortController();
    const loadAlerts = async () => {
      try {
        setAlertsError("");
        setAlertsLoading(true);
        const [nextAlerts, nextOrders] = await Promise.all([
          getAlertsPage(alertMachineFilter, alertStatusFilter === "all" ? "" : alertStatusFilter, severityFilter === "all" ? "" : severityFilter, alertPage, 100, controller.signal),
          getWorkOrdersPage(alertMachineFilter, "", "", 1, 200, controller.signal),
        ]);
        setAlerts(nextAlerts.data);
        setAlertMeta(nextAlerts.meta);
        setWorkOrders(nextOrders.data);
      } catch (cause) {
        if (!(cause instanceof DOMException && cause.name === "AbortError")) {
          setAlertsError(cause instanceof Error ? cause.message : "Unable to load alerts.");
        }
      } finally {
        if (!controller.signal.aborted) setAlertsLoading(false);
      }
    };
    void loadAlerts();
    const timer = window.setInterval(() => void loadAlerts(), 30000);
    return () => { controller.abort(); window.clearInterval(timer); };
  }, [view, alertMachineFilter, alertStatusFilter, severityFilter, alertPage]);

  const selected = machines.find((machine) => machine.machine_id === selectedId);
  const latest = events[0];
  const filtered = machines;
  const faultCount = events.slice(0, 100).filter((event) => Boolean(event.fault)).length;
  const visibleAlerts = alerts;

  const saveAlert = async (alert: Alert, status: Alert["status"]) => {
    setSavingAlert(alert.prediction_id);
    setAlertsError("");
    try {
      const updated = await updateAlert(alert.prediction_id, status, assigneeDrafts[alert.prediction_id] ?? alert.assigned_to ?? "");
      setAlerts((current) => current.map((item) => item.prediction_id === updated.prediction_id ? updated : item));
      setAssigneeDrafts((current) => ({ ...current, [alert.prediction_id]: updated.assigned_to ?? "" }));
    } catch (cause) {
      setAlertsError(cause instanceof Error ? cause.message : "Unable to update alert.");
    } finally {
      setSavingAlert("");
    }
  };


  const createOrder = async (alert: Alert) => {
    setSavingWorkOrder(alert.prediction_id);
    setAlertsError("");
    const feature = alert.top_feature?.replaceAll("_", " ") || "anomaly";
    try {
      const created = await createWorkOrderRequest({
        prediction_id: alert.prediction_id,
        title: `Review ${feature} on ${alert.machine_id}`.slice(0, 120),
        description: `Created from model alert ${alert.prediction_id}. Model ${alert.model_name} v${alert.model_version} reported score ${alert.anomaly_score.toFixed(4)} against threshold ${alert.threshold.toFixed(4)}. Review the recorded telemetry and determine the appropriate maintenance action.`,
        priority: alert.severity === "medium" ? "normal" : alert.severity,
      });
      setWorkOrders((current) => current.some((item) => item.work_order_id === created.work_order_id) ? current : [created, ...current]);
    } catch (cause) {
      setAlertsError(cause instanceof Error ? cause.message : "Unable to create maintenance work order.");
    } finally {
      setSavingWorkOrder("");
    }
  };

  const saveWorkOrder = async (item: WorkOrder, status: WorkOrder["status"]) => {
    setSavingWorkOrder(item.work_order_id);
    setAlertsError("");
    try {
      const updated = await updateWorkOrderRequest(item.work_order_id, status, workOrderAssigneeDrafts[item.work_order_id] ?? item.assigned_to ?? "");
      setWorkOrders((current) => current.map((order) => order.work_order_id === updated.work_order_id ? updated : order));
      setWorkOrderAssigneeDrafts((current) => ({ ...current, [item.work_order_id]: updated.assigned_to ?? "" }));
    } catch (cause) {
      setAlertsError(cause instanceof Error ? cause.message : "Unable to update maintenance work order.");
    } finally {
      setSavingWorkOrder("");
    }
  };

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <a className="brand" href="#" aria-label="LapseSense home"><span className="brand-mark">L</span><span>LapseSense<small>INDUSTRIAL INTELLIGENCE</small></span></a>
        <div className="nav-label">WORKSPACE</div>
        <button className={view === "factory" ? "nav-item active" : "nav-item"} onClick={() => setView("factory")}><span>▦</span> Factory overview</button>
        <button className={view === "alerts" ? "nav-item active" : "nav-item"} onClick={() => setView("alerts")}><span>!</span> Anomaly alerts</button>
        <div className="sidebar-bottom"><span className="status-dot" /> Simulation environment <small>SOFTWARE ONLY</small></div>
      </aside>

      <main className="main-content">
        <header className="topbar"><div><span className="eyebrow">{view === "alerts" ? "OPERATIONS / MODEL OUTPUTS" : "OPERATIONS / OVERVIEW"}</span><h1>{view === "alerts" ? "Anomaly alerts" : "Factory overview"}</h1></div><div className={error ? "connection api-offline" : "connection api-online"}><span className="status-dot" /> {error ? "API connection issue" : loading ? "Connecting to API" : "API connected"} <code>{API_BASE}</code></div></header>

        {view === "alerts" ? (
          <section className="panel alerts-panel">
            <div className="panel-heading"><div><span className="eyebrow">MODEL OUTPUTS</span><h2>Anomaly alerts</h2></div><span className="count-pill">{alertMeta.total} ALERTS · AUTO-REFRESH 30S</span></div>
            <p className="alerts-intro">Only model predictions marked anomalous by the producer appear here. Track acknowledgement, ownership and resolution separately from simulator fault labels.</p>
            <div className="alert-filters">
              <label>Machine <select value={alertMachineFilter} onChange={(event) => { setAlertMachineFilter(event.target.value); setAlertPage(1); }}><option value="">All machines</option>{machines.map((machine) => <option key={machine.machine_id} value={machine.machine_id}>{machine.machine_id}</option>)}</select></label>
              <label>Severity <select value={severityFilter} onChange={(event) => { setSeverityFilter(event.target.value); setAlertPage(1); }}><option value="all">All severities</option><option value="high">High</option><option value="medium">Medium</option><option value="low">Low</option></select></label>
              <label>Status <select value={alertStatusFilter} onChange={(event) => { setAlertStatusFilter(event.target.value); setAlertPage(1); }}><option value="active">Active alerts</option><option value="all">All statuses</option><option value="open">Open</option><option value="acknowledged">Acknowledged</option><option value="resolved">Resolved</option></select></label>
              <button className="range-button" onClick={() => void getAlertsPage(alertMachineFilter, alertStatusFilter === "all" ? "" : alertStatusFilter, severityFilter === "all" ? "" : severityFilter, alertPage, 100).then((result) => { setAlerts(result.data); setAlertMeta(result.meta); }).catch((cause: unknown) => setAlertsError(cause instanceof Error ? cause.message : "Unable to load alerts."))}>Refresh now</button>
            </div>
            {alertsError && <div className="alert error" role="alert">{alertsError}</div>}
            {alertsLoading && alerts.length === 0 ? <div className="empty-state">Loading model alerts…</div> : visibleAlerts.length === 0 ? <div className="empty-state">No model-generated anomaly alerts match these filters.</div> : (
              <div className="alert-list">{visibleAlerts.map((alert) => <article className="alert-card" key={alert.prediction_id}>
                <div className="alert-card-top"><div><span className="eyebrow">{alert.machine_id} · {alert.model_name} v{alert.model_version}</span><h3>{alert.top_feature ? alert.top_feature.replaceAll("_", " ") : "Anomalous model prediction"}</h3></div><span className={`severity-pill severity-${alert.severity}`}>{alert.severity.toUpperCase()}</span></div>
                <div className="alert-metrics"><span>Score <strong>{alert.anomaly_score.toFixed(4)}</strong></span><span>Threshold <strong>{alert.threshold.toFixed(4)}</strong></span><span>Top contribution <strong>{alert.top_feature_contribution === null ? "—" : alert.top_feature_contribution.toFixed(4)}</strong></span></div>
                <div className="alert-workflow"><div className="workflow-meta"><span className={`workflow-status status-${alert.status}`}>{alert.status.toUpperCase()}</span><span>{alert.assigned_to ? `Assigned to ${alert.assigned_to}` : "Unassigned"}</span><span>Updated {new Date(alert.updated_at).toLocaleString()}</span></div><div className="workflow-actions"><input aria-label={`Assignee for ${alert.machine_id}`} maxLength={120} placeholder="Assign to operator…" value={assigneeDrafts[alert.prediction_id] ?? alert.assigned_to ?? ""} onChange={(event) => setAssigneeDrafts((current) => ({ ...current, [alert.prediction_id]: event.target.value }))} /><button className="range-button" disabled={savingAlert === alert.prediction_id} onClick={() => void saveAlert(alert, alert.status)}>Save assignee</button>{alert.status === "open" && <button className="range-button" disabled={savingAlert === alert.prediction_id} onClick={() => void saveAlert(alert, "acknowledged")}>Acknowledge</button>}{alert.status !== "resolved" && <button className="range-button resolve-button" disabled={savingAlert === alert.prediction_id} onClick={() => void saveAlert(alert, "resolved")}>Resolve</button>}{alert.status === "resolved" && <button className="range-button" disabled={savingAlert === alert.prediction_id} onClick={() => void saveAlert(alert, "open")}>Reopen</button>}</div></div><div className="alert-card-foot"><span>{new Date(alert.predicted_at).toLocaleString()}</span><span>Run {alert.run_id}</span></div>
                {workOrders.filter((item) => item.prediction_id === alert.prediction_id).map((item) => <div className="linked-work-order" key={item.work_order_id}>
                  <div className="linked-work-order-heading"><div><span className="eyebrow">MAINTENANCE WORK ORDER</span><strong>{item.title}</strong></div><span className={`work-order-priority priority-${item.priority}`}>{item.priority.toUpperCase()}</span></div>
                  <p>{item.description}</p>
                  <div className="work-order-controls">
                    <span className={`work-order-status work-order-${item.status}`}>{item.status.replaceAll("_", " ").toUpperCase()}</span>
                    <input aria-label={`Work order assignee for ${item.machine_id}`} maxLength={120} placeholder="Assign technician…" value={workOrderAssigneeDrafts[item.work_order_id] ?? item.assigned_to ?? ""} onChange={(event) => setWorkOrderAssigneeDrafts((current) => ({ ...current, [item.work_order_id]: event.target.value }))} />
                    <button className="range-button" disabled={savingWorkOrder === item.work_order_id} onClick={() => void saveWorkOrder(item, item.status)}>Save owner</button>
                    {item.status === "open" && <button className="range-button" disabled={savingWorkOrder === item.work_order_id} onClick={() => void saveWorkOrder(item, "in_progress")}>Start</button>}
                    {item.status === "in_progress" && <button className="range-button" disabled={savingWorkOrder === item.work_order_id} onClick={() => void saveWorkOrder(item, "completed")}>Complete</button>}
                    {(item.status === "completed" || item.status === "cancelled") && <button className="range-button" disabled={savingWorkOrder === item.work_order_id} onClick={() => void saveWorkOrder(item, "open")}>Reopen</button>}
                    {item.status !== "cancelled" && item.status !== "completed" && <button className="range-button resolve-button" disabled={savingWorkOrder === item.work_order_id} onClick={() => void saveWorkOrder(item, "cancelled")}>Cancel</button>}
                  </div>
                  <div className="work-order-foot">Created {new Date(item.created_at).toLocaleString()}{item.completed_at ? ` · Completed ${new Date(item.completed_at).toLocaleString()}` : ""}</div>
                </div>)}
                {!workOrders.some((item) => item.prediction_id === alert.prediction_id) && <div className="create-work-order-row"><span>Turn this alert into a trackable maintenance task.</span><button className="range-button" disabled={savingWorkOrder === alert.prediction_id} onClick={() => void createOrder(alert)}>{savingWorkOrder === alert.prediction_id ? "Creating…" : "Create work order"}</button></div>}
              </article>)}</div>
            )}
            <div className="pagination-controls"><span>Page {alertMeta.page} of {Math.max(1, alertMeta.total_pages)} · {alertMeta.total} results</span><div><button className="range-button" disabled={alertPage <= 1} onClick={() => setAlertPage((page) => page - 1)}>Previous</button><button className="range-button" disabled={alertPage >= alertMeta.total_pages} onClick={() => setAlertPage((page) => page + 1)}>Next</button></div></div>
            <p className="alerts-disclaimer">These are model outputs, not confirmed equipment faults. Severity is assigned by the prediction producer. Assignment is a free-text operator label; maintenance work orders are linked one-to-one with anomaly alerts. Authentication and audit history are not implemented.</p>
          </section>
        ) : (
        <>
        {error && <div className="alert error" role="alert"><strong>Connection issue</strong> {error}. Check that the Go API and PostgreSQL are running.</div>}
        {loading ? <div className="state-panel">Loading factory data…</div> : error && machines.length === 0 ? (
          <div className="state-panel"><h2>Factory data unavailable</h2><p>The dashboard could not reach the LapseSense API.</p><button className="primary-button" onClick={() => { setLoading(true); void refresh(); }}>Retry connection</button></div>
        ) : (
          <>
            <section className="summary-grid">
              <Metric label="REGISTERED MACHINES" value={machineMeta.total.toLocaleString()} />
              <Metric label="EVENTS · VISIBLE MACHINES" value={machines.reduce((sum, machine) => sum + machine.event_count, 0).toLocaleString()} />
              <Metric label="SELECTED MACHINE" value={latest ? latest.operating_state.replaceAll("_", " ") : "—"} />
              <Metric label="FAULT LABELS · LATEST 100" value={faultCount} unit="events" />
            </section>

            <section className="content-grid">
              <div className="panel machine-panel">
                <div className="panel-heading"><div><span className="eyebrow">ASSETS</span><h2>Machine registry</h2></div><span className="count-pill">{machineMeta.total} MACHINES</span></div>
                <input className="search-input" aria-label="Filter machines" placeholder="Search machine ID…" value={query} onChange={(event) => { setQuery(event.target.value); setMachinePage(1); }} />
                {filtered.length === 0 ? <div className="empty-state">No machines match this search.</div> : <div className="machine-list">
                  {filtered.map((machine) => { const freshness = machineFreshness(machine.last_seen_at); return <button key={machine.machine_id} className={machine.machine_id === selectedId ? "machine-row selected" : "machine-row"} onClick={() => setSelectedId(machine.machine_id)}>
                    <span className="machine-icon">M</span><span className="machine-info"><strong>{machine.machine_id}</strong><small>Last seen {formatTime(machine.last_seen_at)}</small><span className={`machine-freshness ${freshness.className}`}><span className="freshness-dot" />{freshness.label}</span></span><span className="event-count">{machine.event_count.toLocaleString()} <small>events</small></span><span className="chevron">›</span>
                  </button>; })}
                </div>}
                <div className="pagination-controls"><span>Page {machineMeta.page} of {Math.max(1, machineMeta.total_pages)} · {machineMeta.total} machines</span><div><button className="range-button" disabled={machinePage <= 1} onClick={() => setMachinePage((page) => page - 1)}>Previous</button><button className="range-button" disabled={machinePage >= machineMeta.total_pages} onClick={() => setMachinePage((page) => page + 1)}>Next</button></div></div>
              </div>

              <div className="panel detail-panel">
                <div className="panel-heading"><div><span className="eyebrow">MACHINE DETAIL</span><h2>{selected?.machine_id ?? "Select a machine"}</h2></div>{selected && <span className={streamConnected ? "live-pill stream-online" : "live-pill stream-offline"}><span className="status-dot" /> {streamConnected ? "LIVE STREAM" : "STREAM RECONNECTING"}</span>}</div>
                {!selected ? <div className="empty-state">No machine is registered yet. Start the simulator and ingestion service to populate the factory.</div> : detailLoading ? <div className="empty-state">Loading telemetry…</div> : detailError ? <div className="empty-state error-text">{detailError}</div> : (
                  <>
                    <div className="metric-grid">
                      <Metric label="TEMPERATURE" value={latest?.sensors.temperature_c.toFixed(1) ?? "—"} unit="°C" />
                      <Metric label="VIBRATION" value={latest?.sensors.vibration_mm_s.toFixed(2) ?? "—"} unit="mm/s" />
                      <Metric label="MOTOR SPEED" value={latest?.sensors.rpm.toFixed(0) ?? "—"} unit="RPM" />
                      <Metric label="LOAD" value={latest?.sensors.load_percent.toFixed(1) ?? "—"} unit="%" />
                    </div>
                    <div className="history-toolbar">
                      <div><span className="eyebrow">HISTORY WINDOW</span><strong>Telemetry range</strong></div>
                      <div className="range-controls" role="group" aria-label="Telemetry time range">
                        {[["1h", "1 hour"], ["6h", "6 hours"], ["24h", "24 hours"], ["7d", "7 days"]].map(([value, label]) =>
                          <button key={value} className={range === value ? "range-button active" : "range-button"} aria-pressed={range === value} onClick={() => setRange(value)}>{label}</button>)}
                      </div>
                    </div>
                    <div className="chart-section-heading"><div><span className="eyebrow">SENSOR TRENDS</span><strong>Multi-sensor history</strong></div><span>Independent scales · {events.length} samples</span></div>
                    <SensorTrendGrid events={events} />
                    <div className="section-heading"><h3>Recent telemetry</h3><span>Newest first · {events.length} records · {range} window</span></div>
                    {events.length === 0 ? <div className="empty-state">No telemetry found in this time window.</div> : <div className="table-wrap"><table><thead><tr><th>TIME</th><th>STATE</th><th>TEMP.</th><th>VIBRATION</th><th>LABEL</th></tr></thead><tbody>{events.slice(0, 8).map((event) => <tr key={event.event_id}><td>{new Date(event.timestamp).toLocaleTimeString()}</td><td>{event.operating_state.replaceAll("_", " ")}</td><td>{event.sensors.temperature_c.toFixed(1)}°</td><td>{event.sensors.vibration_mm_s.toFixed(2)}</td><td>{event.fault ? <span className="fault-tag">{event.fault}</span> : <span className="normal-tag">NORMAL</span>}</td></tr>)}</tbody></table></div>}
                    <div className="section-heading"><h3>Fault timeline</h3><span>Simulator ground truth · {events.filter((event) => Boolean(event.fault)).length} events</span></div>
                    {events.filter((event) => Boolean(event.fault)).length === 0 ? <div className="empty-state">No simulator fault labels in this time window.</div> : <ol className="fault-timeline">{events.filter((event) => Boolean(event.fault)).slice(0, 12).map((event) => <li key={event.event_id}><span className="timeline-marker" /><div><strong>{event.fault}</strong><small>{new Date(event.timestamp).toLocaleString()} · {event.operating_state.replaceAll("_", " ")}</small></div></li>)}</ol>}
                  </>
                )}
              </div>
            </section>
            <footer className="footer-note">LapseSense is a software-only digital twin. Values and fault labels shown here originate from simulated telemetry, not physical equipment.</footer>
          </>
        )}
        </>
        )}
      </main>
    </div>
  );
}