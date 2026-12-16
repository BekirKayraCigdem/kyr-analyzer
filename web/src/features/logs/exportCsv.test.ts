import { afterEach, describe, expect, it, vi } from "vitest";
import { buildCsv, collectRows, exportFileName } from "./exportCsv";

afterEach(() => vi.unstubAllGlobals());

const page = (ids: string[], next: string) => new Response(JSON.stringify({ data: { rows: ids.map((id) => ({ id, ts: 1_765_289_109_000, action: "deny" })), next } }), { status: 200 });

describe("CSV dışa aktarma", () => {
  it("imleçle sayfalar, ilerlemeyi bildirir, başlık + satırlar üretir", async () => {
    const urls: string[] = [];
    vi.stubGlobal("fetch", vi.fn(async (u: string) => {
      urls.push(u);
      return u.includes("cursor=b") ? page(["c"], "") : page(["a", "b"], "b");
    }));
    const progress: number[] = [];
    const res = await collectRows(new URLSearchParams("range=24h&type=traffic"), ["ts", "action"], { onProgress: (n) => progress.push(n) });
    expect(res.rows.map((r) => r.id)).toEqual(["a", "b", "c"]);
    expect(res.capped).toBe(false);
    expect(progress).toEqual([2, 3]);
    expect(urls[0]).toContain("limit=500");
    expect(urls[0]).toContain("type=traffic");
    expect(urls[0]).toContain("columns=ts%2Caction");
    expect(urls[1]).toContain("cursor=b");
    const csv = buildCsv(["ts", "action"], res.rows).replace(/^﻿/, "").split("\r\n");
    expect(csv[0]).toBe("ts,action");
    expect(csv).toHaveLength(4);
    expect(csv[1]).toBe("2025-12-09T14:05:09.000Z,deny");
  });

  it("üst sınırda durur ve capped bildirir", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => page(["a", "b"], "n")));
    const res = await collectRows(new URLSearchParams(), ["ts"], { max: 4 });
    expect(res.rows).toHaveLength(4);
    expect(res.capped).toBe(true);
  });

  it("iptal sinyali istekte iletilir; iptalden sonra yeni sayfa çekilmez ve AbortError atılır", async () => {
    const fetchMock = vi.fn(async (_u: string, init?: RequestInit) => {
      expect(init?.signal).toBeDefined();
      return page(["a", "b"], "n");
    });
    vi.stubGlobal("fetch", fetchMock);
    const ctl = new AbortController();
    await expect(
      collectRows(new URLSearchParams(), ["ts"], { signal: ctl.signal, onProgress: () => ctl.abort() }),
    ).rejects.toMatchObject({ name: "AbortError" });
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("dosya adı tarih damgalıdır", () => {
    expect(exportFileName(new Date(2026, 11, 16, 9, 5))).toBe("kyr-logs-20261216-0905.csv");
  });
});
