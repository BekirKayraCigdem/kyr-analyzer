import { act, cleanup, render, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DevicesPage } from "./DevicesPage";
import { DeviceTable } from "./DeviceTable";
import { UdpWarning } from "./UdpWarning";
import type { Device } from "../../api/types";

const meta = { from: 0, to: 1, source: "hour", step: 3600000 };
const env = (data: unknown) => new Response(JSON.stringify({ meta, data }), { status: 200 });
const dev = (devid: string, agoMs: number) => ({
  devid, devname: devid === "B" ? "" : `fw-${devid}`, source_ip: "10.0.0.1", transport: "udp",
  first_seen: Date.now() - 86400000, last_seen: Date.now() - agoMs, logs_24h: 1200, bytes_24h: 2048, eps_1h: 0.5,
  note: "", status: "active", origin: "auto", key_type: "devid",
});

function Loc() {
  const l = useLocation();
  return <div data-testid="loc">{l.pathname + l.search}</div>;
}

function setup(rows?: () => unknown) {
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    if (u === "/api/devices/unknown") return env([]);
    if (u.startsWith("/api/devices")) return env(rows ? rows() : [dev("A", 10 * 60000 + 5000), dev("B", 90000)]);
    return env([]);
  }));
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={["/devices?range=24h"]}>
        <DevicesPage />
        <Loc />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe("Cihazlar", () => {
  it("5 dk'dan eski cihazda sessiz rozeti çıkar, yenide çıkmaz", async () => {
    setup();
    const a = (await screen.findByText("fw-A", { selector: "td strong" })).closest("tr")!;
    const b = screen.getByText("B", { selector: "td strong" }).closest("tr")!;
    expect(a).toHaveTextContent("sessiz");
    expect(a).toHaveTextContent("10 dk önce");
    expect(b).not.toHaveTextContent("sessiz");
    expect(b).toHaveTextContent("1 dk önce");
  });

  it("satır tıklaması devid'i ayarlayıp Genel Bakış'a gider", async () => {
    setup();
    fireEvent.click((await screen.findByText("fw-A", { selector: "td strong" })).closest("tr")!);
    const loc = screen.getByTestId("loc").textContent!;
    const u = new URL(loc, "http://x");
    expect(u.pathname).toBe("/");
    expect(u.searchParams.getAll("devid")).toEqual(["A"]);
    expect(u.searchParams.get("range")).toBe("24h");
  });

  it("Enter tuşu satırı seçer", async () => {
    setup();
    const row = (await screen.findByText("fw-A", { selector: "td strong" })).closest("tr")!;
    expect(row).toHaveAttribute("tabindex", "0");
    fireEvent.keyDown(row, { key: "Enter" });
    expect(new URL(screen.getByTestId("loc").textContent!, "http://x").searchParams.getAll("devid")).toEqual(["A"]);
  });

  it("zaman ilerleyince sessiz rozeti otomatik olarak çıkar", async () => {
    vi.useFakeTimers({ toFake: ["Date", "setInterval", "clearInterval"] });
    setup(() => [dev("A", 4 * 60000 + 50000)]);
    const row = (await screen.findByText("fw-A", { selector: "td strong" })).closest("tr")!;
    expect(row).not.toHaveTextContent("sessiz");
    act(() => {
      vi.advanceTimersByTime(30_000);
    });
    expect(row).toHaveTextContent("sessiz");
  });

  it("cihaz yoksa Cihaz yok yazar", async () => {
    setup(() => []);
    expect(await screen.findByText("Cihaz yok")).toBeInTheDocument();
  });
});

describe("DeviceTable sınırı", () => {
  const d = (last: number): Device => ({ devid: "X", devname: "", source_ip: "", transport: "", first_seen: 0, last_seen: last, logs_24h: 0, bytes_24h: 0, eps_1h: 0, note: "", status: "active", origin: "auto", key_type: "devid" });
  it("tam 5 dk rozet göstermez, 5 dk 1 ms gösterir", () => {
    const now = 10_000_000;
    const { rerender } = render(<DeviceTable rows={[d(now - 300_000)]} now={now} onSelect={() => {}} />);
    expect(screen.queryByText("sessiz")).toBeNull();
    rerender(<DeviceTable rows={[d(now - 300_001)]} now={now} onSelect={() => {}} />);
    expect(screen.getByText("sessiz")).toBeInTheDocument();
  });
});

describe("UDP uyarısı", () => {
  const mk = (devid: string, devname: string, transport: string): Device => ({ devid, devname, source_ip: "", transport, first_seen: 0, last_seen: 0, logs_24h: 0, bytes_24h: 0, eps_1h: 0, note: "", status: "active", origin: "auto", key_type: "devid" });
  const wrap = (ui: React.ReactElement) =>
    render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>{ui}</QueryClientProvider>);

  it("yalnızca udp cihazlar için uyarı çıkar", () => {
    vi.stubGlobal("fetch", vi.fn(async () => env([])));
    wrap(<UdpWarning devices={[mk("A", "fw-A", "udp"), mk("B", "fw-B", "tcp"), mk("C", "fw-C", "")]} />);
    const w = screen.getByTestId("udp-warning");
    expect(w).toHaveTextContent("UDP ile gönderen cihaz var");
    expect(w).toHaveTextContent("UDP'de yük altında paket kaybı engellenemez. Kayıpsız toplama için FortiGate'i TCP reliable moda geçirin:");
    expect(w.querySelector("pre")!.textContent).toBe("config log syslogd setting\n    set mode reliable\nend");
    expect(w).toHaveTextContent("fw-A");
    expect(w).not.toHaveTextContent("fw-B");
    expect(w).not.toHaveTextContent("fw-C");
  });

  it("udp cihaz yoksa uyarı çıkmaz", () => {
    vi.stubGlobal("fetch", vi.fn(async () => env([])));
    wrap(<UdpWarning devices={[mk("B", "fw-B", "tcp")]} />);
    expect(screen.queryByTestId("udp-warning")).toBeNull();
  });

  it("çekirdek düşürmesi varsa sayıyı ekler", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => env({ last_24h: { udp_kernel_drops: 42 } })));
    wrap(<UdpWarning devices={[mk("A", "fw-A", "udp")]} />);
    expect(await screen.findByText("Son 24 saatte çekirdek 42 UDP paketini düşürdü.")).toBeInTheDocument();
  });

  it("tabloda UDP rozeti yalnızca udp satırında", () => {
    render(<DeviceTable rows={[mk("A", "fw-A", "udp"), mk("B", "fw-B", "tcp")]} now={0} onSelect={() => {}} />);
    const a = screen.getByText("fw-A", { selector: "td strong" }).closest("tr")!;
    const b = screen.getByText("fw-B", { selector: "td strong" }).closest("tr")!;
    expect(within(a).getByText("UDP")).toBeInTheDocument();
    expect(within(b).queryByText("UDP")).toBeNull();
  });
});

type Call = { url: string; method: string; body?: unknown };

function setupAdmin(opts: { role?: string; devices?: unknown[]; unknown?: unknown[]; mode?: string; onWrite?: (c: Call) => Response | undefined } = {}) {
  const calls: Call[] = [];
  const devices = opts.devices ?? [{ ...dev("A", 1000), devid: "fw-A", devname: "fw-A" }];
  vi.stubGlobal("fetch", vi.fn(async (u: string, init?: RequestInit) => {
    const method = init?.method ?? "GET";
    if (method !== "GET") {
      const call = { url: u, method, body: init?.body ? JSON.parse(String(init.body)) : undefined };
      calls.push(call);
      const custom = opts.onWrite?.(call);
      if (custom) return custom;
      if (method === "POST") return new Response(JSON.stringify({ data: { devid: "ip:10.1.1.1" } }), { status: 201 });
      return new Response(null, { status: method === "DELETE" && u.includes("purge") ? 202 : 204 });
    }
    if (u === "/api/auth/me") return env({ username: "u", role: opts.role ?? "yonetici" });
    if (u === "/api/settings") return env({ values: { "devices.accept_mode": opts.mode ?? "auto" }, applied: {} });
    if (u === "/api/devices/unknown") return env(opts.unknown ?? []);
    if (u === "/api/devices") return env(devices);
    return env([]);
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={["/devices"]}>
        <DevicesPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}

describe("Cihaz yönetimi", () => {
  it("adds a device by IP only", async () => {
    const calls = setupAdmin();
    fireEvent.click(await screen.findByRole("button", { name: "Cihaz ekle" }));
    const dlg = await screen.findByRole("dialog", { name: "Cihaz ekle" });
    fireEvent.change(within(dlg).getByLabelText("Kaynak IP"), { target: { value: "10.1.1.1" } });
    fireEvent.change(within(dlg).getByLabelText("Ad"), { target: { value: "şube" } });
    fireEvent.click(within(dlg).getByRole("button", { name: "Kaydet" }));
    await waitFor(() => expect(calls.find((c) => c.method === "POST")).toBeTruthy());
    expect(calls.find((c) => c.method === "POST")).toMatchObject({ url: "/api/devices", body: { source_ip: "10.1.1.1", devname: "şube", note: "" } });
    expect((calls.find((c) => c.method === "POST")!.body as object)).not.toHaveProperty("devid");
  });

  it("delete with purge requires typing devid", async () => {
    const calls = setupAdmin({ devices: [{ ...dev("A", 1000), devid: "ip:10.0.0.9", key_type: "ip" }], mode: "auto" });
    fireEvent.click(await screen.findByRole("button", { name: "Sil" }));
    const dlg = await screen.findByRole("dialog", { name: "Cihazı sil" });
    expect(within(dlg).getByText(/Cihaz log göndermeye devam ederse yeniden kaydolur/)).toBeInTheDocument();
    fireEvent.click(within(dlg).getByLabelText("Kaydı ve tüm geçmiş verisini sil"));
    expect(within(dlg).getByText("Yalnız ham loglar silinir; özetlerde kaynak IP tutulmaz.")).toBeInTheDocument();
    const sil = within(dlg).getByRole("button", { name: "Sil" });
    expect(sil).toBeDisabled();
    fireEvent.change(within(dlg).getByLabelText("Onay için cihaz kimliğini yazın"), { target: { value: "ip:10.0.0.9" } });
    expect(sil).toBeEnabled();
    fireEvent.click(sil);
    await waitFor(() => expect(calls.find((c) => c.method === "DELETE")).toBeTruthy());
    expect(calls.find((c) => c.method === "DELETE")!.url).toBe("/api/devices/ip%3A10.0.0.9?purge=1&confirm=ip%3A10.0.0.9");
  });

  it("unknown sender Ekle posts devid or ip", async () => {
    const calls = setupAdmin({
      unknown: [
        { source_ip: "10.2.2.2", devid: "FGT1", devname: "fw1", count: 5, first_seen: 1, last_seen: 2, sample: "x" },
        { source_ip: "10.3.3.3", devid: "", devname: "", count: 2, first_seen: 1, last_seen: 2, sample: "y" },
      ],
    });
    const box = await screen.findByTestId("unknown-senders");
    const rows = await within(box).findAllByRole("row");
    fireEvent.click(within(rows[1]).getByRole("button", { name: "Ekle" }));
    await waitFor(() => expect(calls.filter((c) => c.method === "POST")).toHaveLength(1));
    fireEvent.click(within((await within(box).findAllByRole("row"))[2]).getByRole("button", { name: "Ekle" }));
    await waitFor(() => expect(calls.filter((c) => c.method === "POST")).toHaveLength(2));
    const posts = calls.filter((c) => c.method === "POST");
    expect(posts[0].body).toEqual({ devid: "FGT1", devname: "fw1" });
    expect(posts[1].body).toEqual({ source_ip: "10.3.3.3", devname: "" });
  });

  it("switching to registered with no devices asks confirmation", async () => {
    const calls = setupAdmin({ devices: [] });
    const sel = await screen.findByLabelText("Kabul modu");
    await waitFor(() => expect(sel).toBeEnabled());
    fireEvent.change(sel, { target: { value: "registered" } });
    expect(await screen.findByText("Kayıtlı cihaz yok; tüm loglar reddedilecek. Devam edilsin mi?")).toBeInTheDocument();
    expect(calls.filter((c) => c.method === "PUT")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Devam" }));
    await waitFor(() => expect(calls.find((c) => c.method === "PUT")).toBeTruthy());
    expect(calls.find((c) => c.method === "PUT")!.body).toEqual({ "devices.accept_mode": "registered" });
  });

  it("viewer sees no write buttons", async () => {
    const unknown = [{ source_ip: "10.2.2.2", devid: "", devname: "", count: 1, first_seen: 1, last_seen: 2, sample: "" }];
    const names = ["Cihaz ekle", "Düzenle", "Engelle", "Sil", "Ekle"];
    // Pozitif kontrol: yönetici aynı sayfada düğmeleri görür.
    setupAdmin({ unknown });
    await screen.findByText("10.2.2.2");
    for (const n of names) expect(screen.getAllByRole("button", { name: n }).length).toBeGreaterThan(0);
    cleanup();
    setupAdmin({ role: "izleyici", unknown });
    await screen.findByText("10.2.2.2");
    await waitFor(() => expect(fetch).toHaveBeenCalledWith("/api/auth/me", expect.anything()));
    // me yanıtı işlenene dek bekle: kabul modu seçimi izleyicide kapalı kalır, ama rol çözüldüğünde yönetici düğmeleri yok.
    await new Promise((r) => setTimeout(r, 50));
    for (const n of [...names, "Engeli kaldır"]) expect(screen.queryByRole("button", { name: n })).toBeNull();
    expect(screen.getByLabelText("Kabul modu")).toBeDisabled();
  });

  it("Engelle tek istekte status blocked ile ekler", async () => {
    const calls = setupAdmin({ unknown: [{ source_ip: "10.3.3.3", devid: "", devname: "x", count: 2, first_seen: 1, last_seen: 2, sample: "" }] });
    fireEvent.click(await within(await screen.findByTestId("unknown-senders")).findByRole("button", { name: "Engelle" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(calls[0]).toMatchObject({ method: "POST", url: "/api/devices", body: { source_ip: "10.3.3.3", devname: "x", status: "blocked" } });
  });

  it("Engelle 409 alırsa mevcut kaydı PATCH ile engeller", async () => {
    const calls = setupAdmin({
      unknown: [{ source_ip: "10.3.3.3", devid: "", devname: "", count: 2, first_seen: 1, last_seen: 2, sample: "" }],
      onWrite: (c) => (c.method === "POST" ? new Response(JSON.stringify({ error: "cihaz zaten kayıtlı" }), { status: 409 }) : undefined),
    });
    fireEvent.click(await within(await screen.findByTestId("unknown-senders")).findByRole("button", { name: "Engelle" }));
    await waitFor(() => expect(calls.find((c) => c.method === "PATCH")).toBeTruthy());
    expect(calls.find((c) => c.method === "PATCH")).toMatchObject({ url: "/api/devices/ip%3A10.3.3.3", body: { status: "blocked" } });
  });

  it("Ekle 409 alırsa (engelli kayıt) mevcut kaydı PATCH ile etkinleştirir", async () => {
    const calls = setupAdmin({
      unknown: [{ source_ip: "10.3.3.3", devid: "FGT7", devname: "", count: 2, first_seen: 1, last_seen: 2, sample: "" }],
      onWrite: (c) => (c.method === "POST" ? new Response(JSON.stringify({ error: "cihaz zaten kayıtlı" }), { status: 409 }) : undefined),
    });
    fireEvent.click(await within(await screen.findByTestId("unknown-senders")).findByRole("button", { name: "Ekle" }));
    await waitFor(() => expect(calls.find((c) => c.method === "PATCH")).toBeTruthy());
    expect(calls.find((c) => c.method === "PATCH")).toMatchObject({ url: "/api/devices/FGT7", body: { status: "active" } });
    expect(screen.queryByText(/eklenemedi/)).toBeNull();
  });

  it("Engelle başarısız olursa göndericiyi adlandıran iletiyi gösterir", async () => {
    setupAdmin({
      unknown: [{ source_ip: "10.3.3.3", devid: "FGT9", devname: "", count: 2, first_seen: 1, last_seen: 2, sample: "" }],
      onWrite: () => new Response(JSON.stringify({ error: "iç hata" }), { status: 500 }),
    });
    fireEvent.click(await within(await screen.findByTestId("unknown-senders")).findByRole("button", { name: "Engelle" }));
    expect(await screen.findByText("FGT9 engellenemedi: iç hata")).toBeInTheDocument();
  });

  it("satırdaki Engelle/Engeli kaldır durumu PATCH ile değiştirir", async () => {
    const calls = setupAdmin({ devices: [{ ...dev("A", 1000), devid: "A", status: "active" }, { ...dev("B", 1000), devid: "B", status: "blocked" }] });
    const rowOf = async (id: string) => (await screen.findAllByText(id, { selector: "td:nth-child(2)" }))[0].closest("tr")!;
    fireEvent.click(within(await rowOf("A")).getByRole("button", { name: "Engelle" }));
    // Onay penceresi cihazı adıyla söyler; onaylanmadan PATCH gitmez.
    let dlg = await screen.findByRole("dialog", { name: /engellensin mi/ });
    expect(within(dlg).getByText(/engellenecek/)).toBeInTheDocument();
    expect(calls).toHaveLength(0);
    fireEvent.click(within(dlg).getByRole("button", { name: "İptal" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(calls).toHaveLength(0);
    fireEvent.click(within(await rowOf("A")).getByRole("button", { name: "Engelle" }));
    dlg = await screen.findByRole("dialog", { name: /engellensin mi/ });
    fireEvent.click(within(dlg).getByRole("button", { name: "Cihazı engelle" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(calls[0]).toMatchObject({ method: "PATCH", url: "/api/devices/A", body: { status: "blocked" } });
    fireEvent.click(within(await rowOf("B")).getByRole("button", { name: "Engeli kaldır" }));
    dlg = await screen.findByRole("dialog", { name: /engel kaldırılsın mı/ });
    fireEvent.click(within(dlg).getByRole("button", { name: "Engeli kaldır" }));
    await waitFor(() => expect(calls).toHaveLength(2));
    expect(calls[1]).toMatchObject({ method: "PATCH", url: "/api/devices/B", body: { status: "active" } });
  });

  it("silme penceresindeki Engelle kısayolu PATCH atar", async () => {
    const calls = setupAdmin({ mode: "auto" });
    fireEvent.click(await screen.findByRole("button", { name: "Sil" }));
    const dlg = await screen.findByRole("dialog", { name: "Cihazı sil" });
    await within(dlg).findByText(/yeniden kaydolur/);
    fireEvent.click(within(dlg).getByRole("button", { name: "Engelle" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(calls[0]).toMatchObject({ method: "PATCH", url: "/api/devices/fw-A", body: { status: "blocked" } });
  });

  it("düzenleme devname ve note'u PATCH eder", async () => {
    const calls = setupAdmin();
    fireEvent.click(await screen.findByRole("button", { name: "Düzenle" }));
    const dlg = await screen.findByRole("dialog", { name: "Cihazı düzenle" });
    fireEvent.change(within(dlg).getByLabelText("Ad"), { target: { value: "yeni" } });
    fireEvent.change(within(dlg).getByLabelText("Not"), { target: { value: "not1" } });
    fireEvent.click(within(dlg).getByRole("button", { name: "Kaydet" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(calls[0]).toMatchObject({ method: "PATCH", url: "/api/devices/fw-A", body: { devname: "yeni", note: "not1" } });
  });

  it("purge'süz silme sorgu parametresiz DELETE atar", async () => {
    const calls = setupAdmin();
    fireEvent.click(await screen.findByRole("button", { name: "Sil" }));
    const dlg = await screen.findByRole("dialog", { name: "Cihazı sil" });
    fireEvent.click(within(dlg).getByRole("button", { name: "Sil" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(calls[0]).toMatchObject({ method: "DELETE", url: "/api/devices/fw-A" });
  });
});
