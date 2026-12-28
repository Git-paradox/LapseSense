export type Machine = {
  machine_id: string;
  created_at: string;
  last_seen_at: string;
  event_count: number;
};

export type Telemetry = {
  event_id: string;
  schema_version: number;
  run_id: string;
  machine_id: string;
  timestamp: string;
  ingested_at: string;
  sequence: number;
  operating_state: string;
  sensors: {
    temperature_c: number;
    vibration_mm_s: number;
    rpm: number;
    load_percent: number;
  };
  fault: string | null;
};

export type Alert = {
  prediction_id: string;
  machine_id: string;
  run_id: string;
  predicted_at: string;
  model_name: string;
  model_version: string;
  anomaly_score: number;
  threshold: number;
  severity: "low" | "medium" | "high";
  top_feature: string | null;
  top_feature_contribution: number | null;
  feature_contributions: Record<string, number>;
  model_metadata: Record<string, unknown>;
};

type ListResponse<T> = { data: T[] };

const API_BASE = (import.meta.env.VITE_API_BASE_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");

async function request<T>(path: string, signal?: AbortSignal): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, { signal });
  if (!response.ok) {
    throw new Error(`API request failed (${response.status})`);
  }
  return response.json() as Promise<T>;
}

export async function getMachines(signal?: AbortSignal): Promise<Machine[]> {
  const result = await request<ListResponse<Machine>>("/api/v1/machines", signal);
  return result.data;
}

export async function getTelemetry(
  machineId: string,
  from: string,
  to: string,
  signal?: AbortSignal,
): Promise<Telemetry[]> {
  const params = new URLSearchParams({ from, to, limit: "500" });
  return (await request<ListResponse<Telemetry>>(
    `/api/v1/machines/${encodeURIComponent(machineId)}/telemetry?${params}`,
    signal,
  )).data;
}

export async function getAlerts(machineId = "", limit = 100, signal?: AbortSignal): Promise<Alert[]> {
  const params = new URLSearchParams({ limit: String(limit) });
  if (machineId) params.set("machine_id", machineId);
  return (await request<ListResponse<Alert>>(`/api/v1/alerts?${params}`, signal)).data;
}

export { API_BASE };

export function subscribeTelemetry(machineId: string, onEvent: (event: Telemetry) => void, onStatus: (connected: boolean) => void): () => void {
  const source = new EventSource(`${API_BASE}/api/v1/machines/${encodeURIComponent(machineId)}/stream`);
  source.onopen = () => onStatus(true);
  source.onmessage = (message) => {
    try { onEvent(JSON.parse(message.data) as Telemetry); } catch { /* Ignore malformed stream frames. */ }
  };
  source.onerror = () => onStatus(false);
  return () => source.close();
}
