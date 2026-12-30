import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Device } from "../api/types";
import { BlockScript, blockScript } from "../features/anomalies/BlockScript";
import { ConnectGuide } from "../features/bans/ConnectGuide";
import { DeviceTable } from "../features/devices/DeviceTable";
import { UdpWarning } from "../features/devices/UdpWarning";

const dev = (devid: string, vendor: string, transport = "udp") =>
  ({ devid, devname: devid, source_ip: "10.0.0.1", transport, first_seen: 1, last_seen: 1, logs_24h: 0, bytes_24h: 0, eps_1h: 0, note: "", status: "active", origin: "auto", key_type: "devid", vendor }) as Device;

function show(ui: ReactNode, devices: Device[]) {
  vi.stubGlobal("fetch", vi.fn(async (u: string) => new Response(JSON.stringify({ data: u.startsWith("/api/devices") ? devices : {} }), { status: 200 })));
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>{ui}</QueryClientProvider>);
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("güvenlik duvarı markası", () => {
  it("cihaz satırında yazar", () => {
    show(<DeviceTable rows={[dev("A", "fortinet"), dev("B", "paloalto")]} now={1} onSelect={() => {}} />, []);
    expect(screen.getByText("FortiGate")).toBeInTheDocument();
    expect(screen.getByText("Palo Alto")).toBeInTheDocument();
  });

  it("hiç log göndermemiş cihazda 1970'ten beri geçen süre yazmaz", () => {
    show(<DeviceTable rows={[{ ...dev("ip:1.1.1.1", ""), first_seen: 0, last_seen: 0 }]} now={Date.now()} onSelect={() => {}} />, []);
    expect(screen.getAllByText("henüz yok")).toHaveLength(2);
    expect(screen.queryByText(/gün önce/)).toBeNull();
  });

  it("UDP uyarısı yalnız ilgili markanın çözümünü gösterir", () => {
    show(<UdpWarning devices={[dev("B", "paloalto"), dev("A", "fortinet", "tcp")]} />, []);
    const w = screen.getByTestId("udp-warning");
    expect(w).toHaveTextContent("Server Profiles");
    expect(w).not.toHaveTextContent("config log syslogd");
  });

  it("engelleme komutu markaya göre değişir", async () => {
    expect(blockScript("1.2.3.4", "paloalto")).toContain('set address "KYR-BLOCK-1.2.3.4" ip-netmask 1.2.3.4/32');
    expect(blockScript("1.2.3.4")).toContain("config firewall address");
    show(<BlockScript ip="1.2.3.4" />, [dev("A", "fortinet"), dev("B", "paloalto")]);
    fireEvent.click(await screen.findByRole("button", { name: "Palo Alto", hidden: true }));
    expect(screen.getByText(/set address-group "KYR-BLOCKLIST"/)).toBeInTheDocument();
  });

  it("yalnız Palo Alto varsa bağlama adımları onunla açılır", async () => {
    show(<ConnectGuide feed={{ user: "fortigate", ready: false, pulls: {} }} />, [dev("B", "paloalto")]);
    expect(await screen.findByTestId("con-pan-feed")).toHaveTextContent("/api/feed/public.txt");
    fireEvent.click(screen.getByRole("button", { name: "FortiGate" }));
    expect(screen.getByTestId("con-feed")).toHaveTextContent("config system external-resource");
  });
});
