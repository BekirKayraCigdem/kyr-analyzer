import type { TKey } from "../../i18n";

// MITRE ATT&CK (Enterprise) eşlemesi. Teknik adları ATT&CK'taki İngilizce adlardır; taktik adları çevrilir.
export const TACTICS = ["initial", "evasion", "credential", "discovery", "lateral", "c2", "exfil"] as const;
export type Tactic = (typeof TACTICS)[number];
export type Technique = { id: string; name: string; tactic: Tactic };

const MAP: Record<string, Technique> = {
  threat_passed: { id: "T1190", name: "Exploit Public-Facing Application", tactic: "initial" },
  new_threat: { id: "T1190", name: "Exploit Public-Facing Application", tactic: "initial" },
  new_admin_source: { id: "T1078", name: "Valid Accounts", tactic: "initial" },
  config_change: { id: "T1562.004", name: "Disable or Modify System Firewall", tactic: "evasion" },
  new_exposure: { id: "T1133", name: "External Remote Services", tactic: "initial" },
  impossible_travel: { id: "T1078", name: "Valid Accounts", tactic: "initial" },
  new_login_country: { id: "T1078", name: "Valid Accounts", tactic: "initial" },
  odd_hour_login: { id: "T1078", name: "Valid Accounts", tactic: "initial" },
  password_spray: { id: "T1110.003", name: "Brute Force: Password Spraying", tactic: "credential" },
  brute_force: { id: "T1110", name: "Brute Force", tactic: "credential" },
  service_brute: { id: "T1110", name: "Brute Force", tactic: "credential" },
  outbreak: { id: "T1204", name: "User Execution", tactic: "initial" },
  port_scan: { id: "T1046", name: "Network Service Discovery", tactic: "discovery" },
  host_sweep: { id: "T1018", name: "Remote System Discovery", tactic: "discovery" },
  lateral_movement: { id: "T1021", name: "Remote Services", tactic: "lateral" },
  compromised_host: { id: "T1071", name: "Application Layer Protocol", tactic: "c2" },
  intel_contact: { id: "T1071", name: "Application Layer Protocol", tactic: "c2" },
  intel_inbound: { id: "T1190", name: "Exploit Public-Facing Application", tactic: "initial" },
  beacon: { id: "T1071", name: "Application Layer Protocol", tactic: "c2" },
  dns_tunnel: { id: "T1071.004", name: "Application Layer Protocol: DNS", tactic: "c2" },
  new_upload_dest: { id: "T1567", name: "Exfiltration Over Web Service", tactic: "exfil" },
  slow_upload: { id: "T1030", name: "Data Transfer Size Limits", tactic: "exfil" },
  upload_spike: { id: "T1048", name: "Exfiltration Over Alternative Protocol", tactic: "exfil" },
};

export const techniqueOf = (kind: string): Technique | undefined => MAP[kind];
export const tacticKey = (t: Tactic): TKey => `mitre.${t}`;
export const techniqueUrl = (id: string) => `https://attack.mitre.org/techniques/${id.replace(".", "/")}/`;
