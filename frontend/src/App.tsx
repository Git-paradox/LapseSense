import { useCallback, useEffect, useMemo, useState } from "react";
import { API_BASE, getMachines, getTelemetry, subscribeTelemetry, type Machine, type Telemetry } from "./api";

function formatTime(value: string): string {
  if (!value || value.startsWith("0001-")) return "No events yet";
  return new Date(value).toLocaleString();
}

function Metric({ label, value, unit }: { label: string; value: string | number; unit?: string }) {
  return <div className="metric"><span>{label}</span><strong>{value}<small>{unit}</small></strong></div>;
}

function TrendChart({ events }: { events: Telemetry[] }) {
  const points = [...events].reverse();
  const values = points.map((event) => event.sensors.temperature_c);
  if (values.length < 2) {
    return <div className="chart-empty">Not enough telemetry to draw a trend yet.</div>;
  }
  const min = Math.min(...values);
  const max = Math.max(...values);
  const range = max - min || 1;
  const coords = values.map((value, index) => {
    const x = 12 + (index / (values.length - 1)) * 676;
    const y = 146 - ((value - min) / range) * 116;
    return `${x},${y}`;
  }).join(" ");
  return (
    <div className="chart-wrap">
      <div className="chart-labels"><span>Temperature · °C</span><span>{min.toFixed(1)}° — {max.toFixed(1)}°</span></div>
      <svg viewBox="0 0 700 165" role="img" aria-label="Temperature trend over the latest telemetry events">
        {[30, 70, 110, 150].map((y) => <line key={y} x1="12" x2="688" y1={y} y2={y} className="grid-line" />)}
        <polyline points={coords} className="trend-line" />
      </svg>
      <div className="chart-foot"><span>Older</span><span>Latest</span></div>
    </div>
  );
}

export default function App() {
  const [machines, setMachines] = useState<Machine[]>([]);
  const [selectedId, setSelectedId] = useState("");
  const [events, setEvents] = useState<Telemetry[]>([]);
  const [loading, setLoading] = useState(true);
  const [detailLoading, setDetailLoading] = useState(false);
  const [error, setError] = useState("");
  const [detailError, setDetailError] = useState("");
  const [query, setQuery] = useState("");
  const [range, setRange] = useState("24h");
  const [streamConnected, setStreamConnected] = useState(false);

  const refresh = useCallback(async (signal?: AbortSignal) => {
    try {
      setError("");
      const data = await getMachines(signal);
      setMachines(data);
      setSelectedId((current) => current && data.some((machine) => machine.machine_id === current)
        ? current : data[0]?.machine_id ?? "");
    } catch (cause) {
      if (!(cause instanceof DOMException && cause.name === "AbortError")) {
        setError(cause instanceof Error ? cause.message : "Unable to load machines.");
      }
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }, []);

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

  const selected = machines.find((machine) => machine.machine_id === selectedId);
  const latest = events[0];
  const filtered = useMemo(() => machines.filter((machine) =>
    machine.machine_id.toLowerCase().includes(query.toLowerCase())), [machines, query]);
  const faultCount = events.filter((event) => Boolean(event.fault)).length;

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <a className="brand" href="#" aria-label="LapseSense home"><span className="brand-mark">L</span><span>LapseSense<small>INDUSTRIAL INTELLIGENCE</small></span></a>
        <div className="nav-label">WORKSPACE</div>
        <button className="nav-item active"><span>▦</span> Factory overview</button>
        <div className="sidebar-bottom"><span className="status-dot" /> Simulation environment <small>SOFTWARE ONLY</small></div>
      </aside>

      <main className="main-content">
        <header className="topbar"><div><span className="eyebrow">OPERATIONS / OVERVIEW</span><h1>Factory overview</h1></div><div className="connection"><span className="status-dot" /> API endpoint <code>{API_BASE}</code></div></header>

        {error && <div className="alert error" role="alert"><strong>Connection issue</strong> {error}. Check that the Go API and PostgreSQL are running.</div>}
        {loading ? <div className="state-panel">Loading factory data…</div> : error && machines.length === 0 ? (
          <div className="state-panel"><h2>Factory data unavailable</h2><p>The dashboard could not reach the LapseSense API.</p><button className="primary-button" onClick={() => { setLoading(true); void refresh(); }}>Retry connection</button></div>
        ) : (
          <>
            <section className="summary-grid">
              <Metric label="REGISTERED MACHINES" value={machines.length} />
              <Metric label="TOTAL EVENTS STORED" value={machines.reduce((sum, machine) => sum + machine.event_count, 0).toLocaleString()} />
              <Metric label="SELECTED MACHINE" value={latest ? latest.operating_state.replaceAll("_", " ") : "—"} />
              <Metric label="FAULT LABELS · LATEST 100" value={faultCount} unit="events" />
            </section>

            <section className="content-grid">
              <div className="panel machine-panel">
                <div className="panel-heading"><div><span className="eyebrow">ASSETS</span><h2>Machine registry</h2></div><span className="count-pill">{filtered.length} MACHINES</span></div>
                <input className="search-input" aria-label="Filter machines" placeholder="Search machine ID…" value={query} onChange={(event) => setQuery(event.target.value)} />
                {filtered.length === 0 ? <div className="empty-state">No machines match this search.</div> : <div className="machine-list">
                  {filtered.map((machine) => <button key={machine.machine_id} className={machine.machine_id === selectedId ? "machine-row selected" : "machine-row"} onClick={() => setSelectedId(machine.machine_id)}>
                    <span className="machine-icon">M</span><span className="machine-info"><strong>{machine.machine_id}</strong><small>Last seen {formatTime(machine.last_seen_at)}</small></span><span className="event-count">{machine.event_count.toLocaleString()} <small>events</small></span><span className="chevron">›</span>
                  </button>)}
                </div>}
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
                    <div className="chart-panel"><TrendChart events={events} /></div>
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
      </main>
    </div>
  );
}
