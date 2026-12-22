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

// signal: istek sürerken iptal (ör. CSV dışa aktarma); iptalde fetch AbortError ile reddeder.
export async function apiGet<T>(path: string, params?: URLSearchParams, signal?: AbortSignal): Promise<T> {
  const qs = params && params.toString() ? `?${params.toString()}` : "";
  const res = await request(path + qs, { method: "GET", signal });
  return (await res.json()) as T;
}

// Düz metin yanıt (iş günlüğü).
export async function apiGetText(path: string): Promise<string> {
  const res = await request(path, { method: "GET" });
  return await res.text();
}

// Dosya indirme: gövde ve sunucunun Content-Disposition adı (yoksa boş).
export async function apiGetBlob(path: string, params: URLSearchParams): Promise<{ blob: Blob; name: string }> {
  const res = await request(`${path}?${params.toString()}`, { method: "GET" });
  const name = /filename="([^"]+)"/.exec(res.headers.get("Content-Disposition") ?? "")?.[1] ?? "";
  return { blob: await res.blob(), name };
}

// Gövde varsa ayrıştırılıp döner (201/200 yanıtları); 204 için undefined.
export async function apiPost<T = undefined>(path: string, body?: unknown): Promise<T> {
  const res = await request(path, {
    method: "POST",
    headers: body === undefined ? undefined : { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  return (await readBody(res)) as T;
}

async function readBody(res: Response): Promise<unknown> {
  if (res.status === 204) return undefined;
  try {
    return await res.json();
  } catch {
    return undefined;
  }
}

export async function apiPut(path: string, body: unknown): Promise<void> {
  await request(path, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}

export async function apiPatch(path: string, body: unknown): Promise<void> {
  await request(path, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}

// 202/200 gövdesi varsa ayrıştırılıp döner; 204 için undefined.
export async function apiDelete<T = undefined>(path: string): Promise<T> {
  const res = await request(path, { method: "DELETE" });
  return (await readBody(res)) as T;
}

// Çok parçalı dosya yükleme. Content-Type ayarlanmaz: tarayıcı multipart sınırını kendisi koyar.
export async function apiUpload<T>(path: string, file: File): Promise<T> {
  const fd = new FormData();
  fd.append("file", file);
  const res = await request(path, { method: "POST", body: fd });
  return (await readBody(res)) as T;
}
