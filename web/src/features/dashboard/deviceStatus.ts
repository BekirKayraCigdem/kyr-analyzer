import type { Device } from "../../api/types";
import { SILENT_MS } from "../devices/DeviceTable";

export type DevStatus = "online" | "silent" | "blocked";

export function statusOf(d: Device, now: number): DevStatus {
  if (d.status === "blocked") return "blocked";
  return now - d.last_seen > SILENT_MS ? "silent" : "online";
}

export const deviceName = (d: Device) => d.devname || d.devid;
