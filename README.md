<p align="center"><img src="docs/images/banner-en.svg" alt="kyr-analyzer: self-hosted log analytics and threat detection for FortiGate" width="100%"></p>

<p align="center"><b>English</b> · <a href="README.tr.md">Türkçe</a></p>

<p align="center">
<img src="https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.27">
<img src="https://img.shields.io/badge/React-19-149ECA?style=flat-square&logo=react&logoColor=white" alt="React 19">
<img src="https://img.shields.io/badge/ClickHouse-26.3-FFCC01?style=flat-square&logo=clickhouse&logoColor=black" alt="ClickHouse 26.3">
<img src="https://img.shields.io/badge/Ubuntu-22.04%20%7C%2024.04-E95420?style=flat-square&logo=ubuntu&logoColor=white" alt="Ubuntu 22.04 or 24.04">
</p>

kyr-analyzer collects syslog from your FortiGate and Palo Alto firewalls, stores it in ClickHouse and shows it in a fast web panel. Everything runs on one Ubuntu server that you control. The panel is available in English and Turkish, with dark and light themes.

![Overview page](docs/images/overview-en.jpg)

## Quick start

Run this on a clean Ubuntu 22.04 or 24.04 server, as a user with sudo rights:

```bash
curl -fsSL https://raw.githubusercontent.com/BekirKayraCigdem/kyr-analyzer/main/install.sh | sudo bash
```

1. Setup takes 5–15 minutes. When it ends, it prints the panel address, the user name and the administrator password. **The password is shown only once.**
2. Point your FortiGate at the server:

   ```
   config log syslogd setting
       set status enable
       set server "192.0.2.10"
       set mode reliable
       set port 601
       set format default
   end
   ```

   For Palo Alto: [docs/paloalto-setup.md](docs/paloalto-setup.md) (in Turkish).

3. Open the panel. The device appears by itself when its first log arrives. The vendor is detected from the log itself.

Later updates are installed from the **Update** page. If a new version does not start correctly, the server returns to the previous one.

## What it does

| | |
|---|---|
| **What should I do today?** | The overview starts with a short, prioritised list of what needs attention, with the action one click away |
| **Logs** | Filter by any field, search text, zoom into the timeline, save searches, export results |
| **Security events** | Attacks (IPS, antivirus, anomaly, WAF) are kept apart from policy blocks, so blocked apps do not hide real attacks |
| **Anomaly detection** | A scan every 5 minutes finds port scans, brute force and distributed password attacks, lateral movement, unusual uploads, beaconing and more, mapped to MITRE ATT&CK |
| **Incidents** | Related findings are grouped into one incident with a timeline, assignee, notes and a PDF, so an attack is followed in one place |
| **Rule cleanup** | Firewall rules that are unused, too broad or rarely used, worked out from the logs; read only, nothing is changed on the firewall |
| **Attackers** | Internet addresses attacking the network, by method (known attack, password guessing, scanning) and how far they got, grouped by network and bannable from the same page |
| **Internal hosts at risk** | Computers and servers ranked by a risk score that shows its reasons: incidents, findings, services open to the internet and attack records |
| **Account security** | Accounts signing in to the VPN and firewall administration, their countries, hours and risk score, with alerts for sign-ins from two distant countries, a new country or an unusual hour |
| **Security posture** | One score from 0 to 100, exactly what lowers it and by how much, its daily history, a score per firewall, and what to look at first |
| **Data leaks** | Which devices send how much data to which organizations and how, uploaded or blocked files, with alerts for large uploads to a new destination and uploads spread over the day |
| **Exposed services** | Which servers and ports can be reached from the internet, who connects, attacks on them, and an alert when a new one opens |
| **Change history** | Who changed which rule, address, VPN or admin account on the firewall, with old and new values |
| **Audit log** | Who signed in, changed a setting, blocked an address or downloaded a backup, with old and new values; kept for 2 years |
| **Threat lists** | Known malicious addresses are downloaded daily and matched against your logs on the server, showing which device connected and whether it was blocked |
| **Web usage** | Who visited which site, how often and how much traffic it used |
| **PDF reports** | Executive, security, web, user and full reports with the security score, hosts at risk, exposed services, risky accounts and data uploads, on demand or by email on a schedule |
| **Bans** | Bans attackers found in incidents, anomalies and repeated attacks, asks before banning an internal host, and shows whether each ban works. Publishes block lists that FortiGate reads as an External Connector. No administrator access to the firewall is needed |
| **IP lookup** | Country, network owner, first and last activity, ports and peers of any address |
| **Names, not just addresses** | Device names come from the logs, DNS or Active Directory |
| **Alerts** | Email or Telegram notifications for problems and new security incidents |
| **Access** | Roles, two-step sign-in and session management |

## Screenshots

All screenshots use made-up sample data.

### Security events
![Security events: attack map and timeline](docs/images/security-en.jpg)

### Anomalies
![Anomalies: risk score and findings](docs/images/anomalies-en.jpg)

<table>
<tr>
<td width="50%"><b>Log Explorer</b><br><img src="docs/images/logs-en.jpg" alt="Log Explorer"></td>
<td width="50%"><b>Web usage</b><br><img src="docs/images/web-en.jpg" alt="Web usage"></td>
</tr>
<tr>
<td colspan="2"><b>Reports</b><br><img src="docs/images/reports-en.jpg" alt="Reports"></td>
</tr>
</table>

## How it works

```mermaid
flowchart LR
    F[FortiGate and Palo Alto devices] -->|syslog 514 / 601| C[Collector<br>Go]
    C --> D[(ClickHouse)]
    C -.->|if the database is down| S[Disk spool]
    S -.-> D
    D --> A[API<br>Go]
    A --> W[Caddy + React panel]
    A --> N[Alerts and PDF reports]
    W -->|block lists| F
```

- If the database stops, the collector writes logs to disk and loads them when it returns.
- Summary tables keep dashboards fast on long time ranges.
- The database and the API listen only on `127.0.0.1`.

## Requirements

| | |
|---|---|
| System | Ubuntu Server 22.04 or 24.04, amd64 or arm64 |
| Hardware | At least 2 CPUs and 4 GB RAM (8 GB recommended) |
| Disk | About 5 GB plus logs. We measured about 35 bytes per log, so 1 million logs a day use about 13 GB a year |
| Ports | `80/tcp` for the panel, `443/tcp` with TLS, `514/udp`, `514/tcp` and `601/tcp` for syslog |

The panel uses HTTP by default. Add TLS with `--tls internal` or `--tls acme`:

```bash
curl -fsSL https://raw.githubusercontent.com/BekirKayraCigdem/kyr-analyzer/main/install.sh | sudo bash -s -- --tls acme --domain logs.example.com --email you@example.com
```

## Documentation

The detailed documents are in Turkish.

| Document | Content |
|---|---|
| [Technical reference](docs/teknik.md) | Installer options, API, settings, roles, operation, troubleshooting |
| [FortiGate setup](docs/fortigate-setup.md) | Syslog, web usage logs and block lists |
| [Palo Alto setup](docs/paloalto-setup.md) | Syslog, URL and GlobalProtect logs (in Turkish) |
| [Backup and restore](docs/backup.md) | Backup, restore and moving to a new server |
| [Manual installation](deploy/host/INSTALL.md) | What the installer does, step by step |
| [Measurements](docs/dogrulama.md) | Load tests and results |

## Development

```bash
make test       # Go tests
make web-test   # web tests and type check
```

The backend is in `backend/`, the panel in `web/` and the server files in `deploy/`.

## Credits

IP location data: [IP Geolocation by DB-IP](https://db-ip.com) (CC BY 4.0). Report font: [Inter](https://rsms.me/inter/) (SIL Open Font License).

FortiGate is a trademark of Fortinet, Inc. This project is independent and is not affiliated with Fortinet.
