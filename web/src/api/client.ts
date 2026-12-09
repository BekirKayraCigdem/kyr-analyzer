export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

let unauthorizedCb: (() => void) | null = null;

export function onUnauthorized(cb: () => void): void {
  unauthorizedCb = cb;
}

async function request(path: string, init: RequestInit): Promise<Response> {
  const res = await fetch(path, { ...init, credentials: "same-origin" });
  if (res.ok) return res;
  if (res.status === 401) unauthorizedCb?.();
  let msg = "iç hata";
  try {
    const body = await res.json();
    if (body && typeof body.error === "string" && body.error) msg = body.error;
  } catch {
    /* gövde JSON değil */
  }
  throw new ApiError(res.status, msg);
}

export async function apiGet<T>(path: string, params?: URLSearchParams): Promise<T> {
  const qs = params && params.toString() ? `?${params.toString()}` : "";
  const res = await request(path + qs, { method: "GET" });
  return (await res.json()) as T;
}

export async function apiPost(path: string, body?: unknown): Promise<void> {
  await request(path, {
    method: "POST",
    headers: body === undefined ? undefined : { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
}

export async function apiPut(path: string, body: unknown): Promise<void> {
  await request(path, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}
