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
  status: "open" | "acknowledged" | "resolved";
  assigned_to: string | null;
  updated_at: string;
  top_feature: string | null;
  top_feature_contribution: number | null;
  feature_contributions: Record<string, number>;
  model_metadata: Record<string, unknown>;
};


export type WorkOrder = {
  work_order_id: string;
  prediction_id: string;
  machine_id: string;
  title: string;
  description: string;
  priority: "low" | "normal" | "high";
  status: "open" | "in_progress" | "completed" | "cancelled";
  assigned_to: string | null;
  due_at: string | null;
  created_at: string;
  updated_at: string;
  completed_at: string | null;
};

type ListResponse<T> = { data: T[] };
export type PageMeta = { count: number; limit: number; offset: number; page: number; total: number; total_pages: number };
export type PageResponse<T> = { data: T[]; meta: PageMeta };

const API_BASE = (import.meta.env.VITE_API_BASE_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");
const OPERATOR_API_KEY = import.meta.env.VITE_OPERATOR_API_KEY ?? "";

function authHeaders(extra: Record<string, string> = {}): Record<string, string> {
  return { ...extra, Authorization: `Bearer ${OPERATOR_API_KEY}` };
}

async function request<T>(path: string, signal?: AbortSignal): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, { signal, headers: authHeaders() });
  if (!response.ok) {
    throw new Error(`API request failed (${response.status})`);
  }
  return response.json() as Promise<T>;
}

export async function getMachinesPage(search = "", page = 1, limit = 50, signal?: AbortSignal): Promise<PageResponse<Machine>> {
  const params = new URLSearchParams({ page: String(page), limit: String(limit) });
  if (search) params.set("search", search);
  return request<PageResponse<Machine>>("/api/v1/machines?" + params, signal);
}

export async function getMachines(signal?: AbortSignal): Promise<Machine[]> {
  const result = await request<ListResponse<Machine>>("/api/v1/machines", signal);
  return result.data;
}

export async function getTelemetryPage(machineId: string, from: string, to: string, page = 1, limit = 500, signal?: AbortSignal): Promise<PageResponse<Telemetry>> {
  const params = new URLSearchParams({ from, to, page: String(page), limit: String(limit) });
  return request<PageResponse<Telemetry>>("/api/v1/machines/" + encodeURIComponent(machineId) + "/telemetry?" + params, signal);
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

export async function updateAlert(predictionId: string, status: Alert["status"], assignedTo: string): Promise<Alert> {
  const response = await fetch(`${API_BASE}/api/v1/alerts/${encodeURIComponent(predictionId)}`, {
    method: "PATCH",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify({ status, assigned_to: assignedTo }),
  });
  if (!response.ok) throw new Error(`Alert update failed (${response.status})`);
  const result = await response.json() as { data: Alert };
  return result.data;
}

export async function getAlertsPage(machineId = "", status = "", severity = "", page = 1, limit = 100, signal?: AbortSignal): Promise<PageResponse<Alert>> {
  const params = new URLSearchParams({ page: String(page), limit: String(limit) });
  if (machineId) params.set("machine_id", machineId);
  if (status) params.set("status", status);
  if (severity) params.set("severity", severity);
  return request<PageResponse<Alert>>("/api/v1/alerts?" + params, signal);
}

export async function getAlerts(machineId = "", limit = 100, signal?: AbortSignal): Promise<Alert[]> {
  const params = new URLSearchParams({ limit: String(limit) });
  if (machineId) params.set("machine_id", machineId);
  return (await request<ListResponse<Alert>>(`/api/v1/alerts?${params}`, signal)).data;
}


export async function getWorkOrdersPage(machineId = "", status = "", priority = "", page = 1, limit = 100, signal?: AbortSignal): Promise<PageResponse<WorkOrder>> {
  const params = new URLSearchParams({ page: String(page), limit: String(limit) });
  if (machineId) params.set("machine_id", machineId);
  if (status) params.set("status", status);
  if (priority) params.set("priority", priority);
  return request<PageResponse<WorkOrder>>("/api/v1/work-orders?" + params, signal);
}

export async function getWorkOrders(machineId = "", status = "", limit = 200, signal?: AbortSignal): Promise<WorkOrder[]> {
  const params = new URLSearchParams({ limit: String(limit) });
  if (machineId) params.set("machine_id", machineId);
  if (status) params.set("status", status);
  return (await request<ListResponse<WorkOrder>>(`/api/v1/work-orders?${params}`, signal)).data;
}

export async function createWorkOrder(input: {
  prediction_id: string;
  title: string;
  description: string;
  priority: WorkOrder["priority"];
}): Promise<WorkOrder> {
  const response = await fetch(`${API_BASE}/api/v1/work-orders`, {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify(input),
  });
  if (!response.ok) throw new Error(`Work order creation failed (${response.status})`);
  const result = await response.json() as { data: WorkOrder };
  return result.data;
}

export async function updateWorkOrder(workOrderId: string, status: WorkOrder["status"], assignedTo: string): Promise<WorkOrder> {
  const response = await fetch(`${API_BASE}/api/v1/work-orders/${encodeURIComponent(workOrderId)}`, {
    method: "PATCH",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify({ status, assigned_to: assignedTo }),
  });
  if (!response.ok) throw new Error(`Work order update failed (${response.status})`);
  const result = await response.json() as { data: WorkOrder };
  return result.data;
}

export { API_BASE };

export function subscribeTelemetry(machineId: string, onEvent: (event: Telemetry) => void, onStatus: (connected: boolean) => void): () => void {
  const controller = new AbortController();
  void (async () => {
    while (!controller.signal.aborted) {
      try {
        const response = await fetch(`${API_BASE}/api/v1/machines/${encodeURIComponent(machineId)}/stream`, {
          headers: authHeaders({ Accept: "text/event-stream" }),
          signal: controller.signal,
        });
        if (!response.ok || !response.body) throw new Error(`Telemetry stream failed (${response.status})`);
        onStatus(true);
        const reader = response.body.getReader();
        const decoder = new TextDecoder();
        let buffer = "";
        while (true) {
          const { value, done } = await reader.read();
          if (done) break;
          buffer += decoder.decode(value, { stream: true });
          const frames = buffer.split(/\r?\n\r?\n/);
          buffer = frames.pop() ?? "";
          for (const frame of frames) {
            const data = frame.split(/\r?\n/).filter((line) => line.startsWith("data:"))
              .map((line) => line.slice(5).trim()).join("\n");
            if (data) {
              try { onEvent(JSON.parse(data) as Telemetry); } catch { /* Ignore malformed stream frames. */ }
            }
          }
        }
      } catch {
        if (controller.signal.aborted) break;
      }
      if (!controller.signal.aborted) {
        onStatus(false);
        await new Promise((resolve) => window.setTimeout(resolve, 3000));
      }
    }
  })();
  return () => controller.abort();
}
