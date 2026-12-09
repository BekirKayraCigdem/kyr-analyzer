import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, apiGet, apiPost, apiPut, onUnauthorized } from "./client";

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("apiGet", () => {
  it("parametreleri ekler ve same-origin kullanır", async () => {
    const f = vi.fn().mockResolvedValue(json(200, { data: 1 }));
    vi.stubGlobal("fetch", f);
    const out = await apiGet<{ data: number }>("/api/x", new URLSearchParams("a=1"));
    expect(out).toEqual({ data: 1 });
    expect(f).toHaveBeenCalledWith("/api/x?a=1", expect.objectContaining({ credentials: "same-origin" }));
  });

  it("401'de onUnauthorized çağrılır", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(json(401, { error: "oturum yok" })));
    const cb = vi.fn();
    onUnauthorized(cb);
    await expect(apiGet("/api/x")).rejects.toMatchObject({ status: 401 });
    expect(cb).toHaveBeenCalledTimes(1);
  });

  it("hata mesajı gövdedeki error alanından gelir", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(json(400, { error: "geçersiz from değeri" })));
    const err = (await apiGet("/api/x").catch((e) => e)) as ApiError;
    expect(err).toBeInstanceOf(ApiError);
    expect(err.message).toBe("geçersiz from değeri");
    expect(err.status).toBe(400);
  });

  it("gövde yoksa 'iç hata'", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("boom", { status: 500 })));
    await expect(apiGet("/api/x")).rejects.toMatchObject({ message: "iç hata", status: 500 });
  });
});

describe("apiPost", () => {
  it("JSON gövde gönderir", async () => {
    const f = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", f);
    await apiPost("/api/login", { u: "a" });
    expect(f).toHaveBeenCalledWith(
      "/api/login",
      expect.objectContaining({ method: "POST", body: '{"u":"a"}', credentials: "same-origin" }),
    );
  });
});

describe("apiPut", () => {
  it("JSON gövdeyle PUT eder, 204'ü kabul eder", async () => {
    const f = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", f);
    await apiPut("/api/settings", { a: 1 });
    expect(f).toHaveBeenCalledWith(
      "/api/settings",
      expect.objectContaining({ method: "PUT", body: '{"a":1}', headers: { "Content-Type": "application/json" } }),
    );
  });

  it("400 mesajı ApiError olarak fırlar", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(json(400, { error: "x: kötü" })));
    await expect(apiPut("/api/settings", {})).rejects.toMatchObject({ status: 400, message: "x: kötü" });
  });
});
