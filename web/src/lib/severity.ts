// Önem ölçeği: tek doğruluk kaynağı. Renkler theme.css'teki --sev-* belirteçleridir.
export const SEVERITIES = ["critical", "high", "medium", "low", "info"] as const;
export type Severity = (typeof SEVERITIES)[number];

// Tailwind sınıfları (statik dizgeler: JIT tarafından görülebilsin diye).
export const SEVERITY_BG: Record<Severity, string> = {
  critical: "bg-sev-critical",
  high: "bg-sev-high",
  medium: "bg-sev-medium",
  low: "bg-sev-low",
  info: "bg-sev-info",
};
export const SEVERITY_TINT: Record<Severity, string> = {
  critical: "bg-sev-critical/15",
  high: "bg-sev-high/15",
  medium: "bg-sev-medium/15",
  low: "bg-sev-low/15",
  info: "bg-sev-info/15",
};
export const SEVERITY_VAR: Record<Severity, string> = {
  critical: "var(--sev-critical)",
  high: "var(--sev-high)",
  medium: "var(--sev-medium)",
  low: "var(--sev-low)",
  info: "var(--sev-info)",
};
export const SEVERITY_KEY = {
  critical: "sev.critical",
  high: "sev.high",
  medium: "sev.medium",
  low: "sev.low",
  info: "sev.info",
} as const;

const ALIASES: Record<string, Severity> = {
  critical: "critical",
  emergency: "critical",
  alert: "critical",
  high: "high",
  error: "high",
  medium: "medium",
  warning: "medium",
  low: "low",
  notice: "low",
  info: "info",
  information: "info",
  informational: "info",
  debug: "info",
};

// FortiGate'in hem `severity` hem syslog `level` değerlerini beş kademeye indirger.
export function normalizeSeverity(v: string | null | undefined): Severity {
  return ALIASES[(v ?? "").trim().toLowerCase()] ?? "info";
}
