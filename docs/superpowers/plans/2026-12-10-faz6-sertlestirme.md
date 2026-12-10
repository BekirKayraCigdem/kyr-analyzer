# Faz 6 — Sertleştirme Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Close Phase 6 by making the stack visibly healthy or unhealthy, adding the missing UDP warning, backup and restore, and Turkish-aware search. Then measure the spec's speed and load targets on this server and finish the documentation.

**Architecture:**
- Tasks 1–4 are code tasks, done by subagents.
- Tasks 5–6 are measurements the controller runs itself on the live host and the test ClickHouse. These steps need sudo or touch the live stack, so they never go to subagents.
- Task 7 writes the README, using the measured numbers from the ledger.

**Tech Stack:** Go 1.27 (collector and api), ClickHouse 26.3 (BACKUP/RESTORE to a Disk), React and TypeScript (web), Docker Compose, Make.

**Spec:** `docs/superpowers/specs/2026-12-08-kyr-analyzer-design.md`. Phase 6 row: "Yük testi, healthcheck'ler, yedekleme notları, README — 5.000 EPS hedefi; uzun aralık sorguları hızlı; dokümantasyon tamam". Also §7.1 (UDP warning), §10 (targets and durability tests) and §4 (anti-goals).

## Global Constraints

- Hız hedefleri: ~100 milyon satırda Genel Bakış uç noktaları 24 saatlik aralıkta p95 < 300 ms, 30 günlük aralıkta p95 < 2 sn; Log Gezgini'nde filtreli ilk sayfa p95 < 1 sn.
- Yük hedefi: bu sunucuda en az 5.000 EPS sürekli, kayıpsız.
- Dayanıklılık: ClickHouse durdur → spool'a yazılıyor mu → başlat → aktarılıyor mu; `docker compose down/up` ve sunucu reboot sonrası veri ve ayarlar duruyor mu.
- Panel, UDP ile gelen cihazlar için "TCP reliable moda geçin" uyarısı verir.
- Anti-goal: logs must never drop silently. Any loss is counted and shown in the panel.
- Anti-goal: settings or data must never be lost when a container is recreated.
- The collector image is distroless: there is no shell, and the healthcheck runs as the `/collector healthcheck` subcommand.
- `data/` and `.env` stay out of git. Backups land in `data/backups/`, which is also outside git.
- Subagents never get the sudo password, never touch the live stack, and never reboot. Live and host steps (Tasks 5–6 and every deploy) are controller-only.
- All UI copy is Turkish, and user-facing error messages are Turkish.

## Review Focus

1. **A quiet network is not a failure.** With zero traffic and an empty spool, the collector stays healthy indefinitely. It turns unhealthy only when the spool holds data and nothing has been written for 60 s. (Tests: Task 1 `TestHealthQuietIsHealthy`, `TestHealthStuckSpool`.)
2. **The health file can be missing, corrupt or stale.** A file that is missing or unreadable, or whose `updated` time is older than 60 s, means the main loop is dead and the collector is unhealthy. The file is written once at startup, so a fresh start passes. (Task 1 `TestHealthStaleFile`, `TestHealthMissingFile`.)
3. **A restore with a wrong or missing name must not destroy anything.** `make restore` checks that the backup exists, and that `CONFIRM=yes` was given, before it stops services or drops the database. (Task 3, verification step.)
4. **A device that switches from UDP to TCP loses its warning.** Devices whose transport is `tcp` or empty never get the warning. (Task 2 `udp warning only for udp devices`.)
5. **Turkish search works and ASCII search still matches.** A search for `şube` matches `ŞUBE`, and `deny` still matches `DENY`. (Task 4 integration test.)

---

### Task 1: Collector health file and healthcheck

**Files:**
- Create: `backend/internal/ingest/health.go`, `backend/internal/ingest/health_test.go`
- Modify: `backend/internal/ingest/pipeline.go`, `backend/cmd/collector/main.go`

**Interfaces:**
- Produces:
  - `type Health struct { Updated, LastWriteOK time.Time; SpoolBytes int64 }`, serialized as JSON with unix-ms ints `updated`, `last_write_ok` and `spool_bytes`.
  - `func WriteHealth(path string, h Health) error`, which writes atomically: a tmp file, then rename.
  - `func CheckHealth(path string, now time.Time) error`, which returns nil when healthy and otherwise an error with the reason in Turkish.
  - `func (p *Pipeline) LastWriteOK() time.Time`
- Consumes: `(*Spool).Size() int64`. The health file name is `health.json` in `cfg.SpoolDir`. Spool only scans `*.jsonl`, so the file is never mistaken for spool data.

- [ ] **Step 1: Write failing tests in `health_test.go`**

Each case writes a Health with `WriteHealth` into `t.TempDir()`, then calls `CheckHealth(path, now)`:
- `TestHealthQuietIsHealthy`: `Updated=now-5s`, `LastWriteOK` is zero, `SpoolBytes=0`. Expect nil.
- `TestHealthStuckSpool`: `Updated=now-5s`, `LastWriteOK=now-61s`, `SpoolBytes=4096`. Expect an error containing `spool`.
- `TestHealthSpoolButWriting`: `Updated=now-5s`, `LastWriteOK=now-10s`, `SpoolBytes=4096`. Expect nil.
- `TestHealthStaleFile`: `Updated=now-61s`. Expect an error.
- `TestHealthMissingFile` and a corrupt file (`{`). Both expect an error.

Pipeline test: after a successful flush through the existing fake writer, `LastWriteOK()` is no longer zero. After a failed insert, it is unchanged.

- [ ] **Step 2: Run the tests and see them fail**

Run: `cd backend && go test ./internal/ingest/ -run 'Health|LastWrite'`. Expected: build failure, undefined `WriteHealth`.

- [ ] **Step 3: Implement**

- `health.go`: thresholds are the constants `healthStale = 60*time.Second` and `writeStall = 60*time.Second`.
- Pipeline:
  - Store an atomic unix-ms value.
  - Set it after every successful logs insert, both the live insert and the spool replay.
  - Also set it after a spool file is removed because every row in it was filtered.
- `main.go`:
  - Write the health file once before the listeners start, then every 10 s in its own goroutine. Use `KYR_HEALTH_INTERVAL`, default `10s`.
  - The `healthcheck` subcommand keeps the existing TCP dial. It also calls `CheckHealth(filepath.Join(envOr("KYR_SPOOL_DIR", "/data/spool"), "health.json"), time.Now())`. Use the same env var and default as `config.Load`.
  - On failure, print the reason to stderr and return 1.

- [ ] **Step 4: Run the tests and see them pass**

Run: `make test`. Expected: PASS.

- [ ] **Step 5: Commit**

`git commit -m "feat(collector): sağlık dosyası ve takılan spool'u yakalayan healthcheck"`

### Task 2: UDP warning in the panel

**Files:**
- Create: `web/src/features/devices/UdpWarning.tsx`
- Modify: `web/src/features/devices/DevicesPage.tsx`, `web/src/features/devices/DeviceTable.tsx`, `web/src/features/overview/OverviewPage.tsx`, `web/src/features/devices/devices.test.tsx`

**Interfaces:**
- Consumes:
  - `Device.transport` from `/api/devices`, which is `"udp"`, `"tcp"` or `""`.
  - `/api/system` counters: `last_24h.udp_kernel_drops` (`Counters` in `web/src/api/types.ts`).
- Produces: `UdpWarning({ devices }: { devices: Device[] })`. It returns null when no device has `transport === "udp"`.

- [ ] **Step 1: Write failing tests in `devices.test.tsx`**

- `udp warning only for udp devices`:
  - Devices `[udp A, tcp B, "" C]`: the warning lists only A's name (`devname || devid`).
  - Devices `[tcp B]`: no warning is rendered.
- Copy that must appear verbatim:
  - Title: `UDP ile gönderen cihaz var`
  - Text: `UDP'de yük altında paket kaybı engellenemez. Kayıpsız toplama için FortiGate'i TCP reliable moda geçirin:`
  - A `<pre>` block containing:

```
config log syslogd setting
    set mode reliable
end
```

- The row for a UDP device in DeviceTable shows a `UDP` badge with class `badge-warn`, and the row for a TCP device has none.

- [ ] **Step 2: Run the tests and see them fail**

Run: `make web-test`. Expected: the new tests fail.

- [ ] **Step 3: Implement**

- Render `UdpWarning` above the Devices table, and also on the Overview page using the devices query that is already there (or the `/api/devices` hook).
- When `/api/system` `last_24h.udp_kernel_drops > 0`, append: `Son 24 saatte çekirdek {n} UDP paketini düşürdü.`
- Use the `--warning` colour token, and add `.badge-warn` next to `.badge-silent` in `web/src/styles/app.css`.

- [ ] **Step 4: Run the tests and see them pass**

Run: `make web-test && make web-build`. Expected: PASS, and the image builds.

- [ ] **Step 5: Commit**

`git commit -m "feat(web): UDP ile gönderen cihazlar için TCP reliable uyarısı"`

### Task 3: Backup and restore

**Files:**
- Create: `deploy/clickhouse/config.d/backups.xml`, `docs/backup.md`
- Modify: `docker-compose.yml` (clickhouse volume `./data/backups:/backups`), `docker-compose.test.yml` (mount `deploy/clickhouse/config.d/backups.xml` and a tmpfs `/backups`), `Makefile`

**Interfaces:**
- Produces:
  - `make backup [KEEP=7]` writes `data/backups/kyr-YYYYMMDD-HHMMSS.zip` and deletes the oldest files beyond KEEP.
  - `make backups` lists the backups.
  - `make restore NAME=kyr-....zip CONFIRM=yes`

- [ ] **Step 1: Configure the backups disk in `backups.xml`**

Inside `<clickhouse>`:
- `storage_configuration.disks.backups` with `type local` and `path /backups/`.
- `backups.allowed_disk` set to `backups`.
- `backups.allowed_path` set to `/backups/`.

- [ ] **Step 2: Add the Make targets**

`backup`:
- Refuse when free disk (`df` of `data/`) is less than the kyr database's `sum(bytes_on_disk)` from `system.parts`, with the error `boş disk yedek için yetersiz`.
- Run `BACKUP DATABASE kyr TO Disk('backups', '<name>')`. This includes the `settings` table.
- Then prune: `ls -1t data/backups/kyr-*.zip | tail -n +$((KEEP+1)) | xargs -r rm --`.

`restore`, in this exact order:
1. Fail unless `NAME` is set and `data/backups/$(NAME)` exists.
2. Fail unless `CONFIRM=yes`, printing `geri yükleme mevcut kyr veritabanını siler; CONFIRM=yes ekleyin`.
3. `docker compose stop collector api`
4. `DROP DATABASE kyr SYNC`
5. `RESTORE DATABASE kyr FROM Disk('backups', '$(NAME)')`
6. `docker compose up -d collector api`

The `data/backups` directory must be writable by the ClickHouse container user (uid 101). The target runs `mkdir -p data/backups`, and `docs/backup.md` explains the `chown 101:101` step.

- [ ] **Step 3: Verify on the test ClickHouse only**

Never touch the live stack.
1. `docker compose -f docker-compose.test.yml up -d --wait`
2. Create the database `kyr_bk` with a MergeTree table holding 1000 rows.
3. `BACKUP DATABASE kyr_bk TO Disk('backups','t.zip')`
4. `DROP DATABASE kyr_bk SYNC`
5. `RESTORE DATABASE kyr_bk FROM Disk('backups','t.zip')`

Expected: `count()` is 1000. Then `down -v`.

Also check by hand, without the stack: `make restore NAME=missing.zip CONFIRM=yes` and `make restore NAME=<existing> ` without CONFIRM both exit non-zero before any docker command. Use `make -n`, or a fake `data/backups/x.zip` with `docker` shadowed in PATH, to prove no docker call happens.

- [ ] **Step 4: Write `docs/backup.md`, in Turkish**

Cover:
- what the backup includes: all kyr tables, including settings and devices;
- what it does not include: `.env` (secrets: back it up separately and keep it private) and `data/spool`;
- the targets, and restoring onto a new server (copy `.env` and the zip, then `make up`, then `make restore`);
- copying backups off the host (example `rsync data/backups/ user@host:`);
- backups take disk space outside the disk cap, so free disk drops.

- [ ] **Step 5: Commit**

`git commit -m "feat(ops): ClickHouse yedekleme/geri yükleme hedefleri ve belgesi"`

### Task 4: Turkish-aware search

**Files:**
- Modify: `backend/internal/store/reader.go:100`
- Test: the existing logs integration test file in `backend/internal/store/` that covers `q`

- [ ] **Step 1: Write a failing integration test**

Insert a row with `msg='ŞUBE politika DENY'`:
- `q=şube` returns that row (it fails today: an ASCII-only fold);
- `q=deny` returns it;
- `q=xyz` does not.

- [ ] **Step 2: Run it and see it fail**

Run: `make test-integration`. Expected: the `şube` case fails.

- [ ] **Step 3: Implement**

Switch both conditions to `positionCaseInsensitiveUTF8`.

- [ ] **Step 4: Run it and see it pass**

Run: `make test-integration`. Expected: PASS. Bring the test ClickHouse down.

- [ ] **Step 5: Commit**

`git commit -m "fix(api): serbest aramada Türkçe büyük/küçük harf duyarsızlığı"`

### Task 5: Controller-run speed measurement on ~100 M rows

This runs on the test ClickHouse (`kyr_bench`); production data is never touched. It is controller-only.

- [ ] **Step 1: Seed the bench data**

Run `make bench-seed` in the background and record each chunk's duration in the ledger.
- Timebox: if the first chunk takes longer than 6 minutes, rule on a smaller seed (`BENCH_CHUNKS="0 1 2"`, 30 M rows), record it as a ruling, and say so in the README.
- The 30 GB free-disk guard in the Makefile stays.

- [ ] **Step 2: Run the bench**

Run `KYR_BENCH_PASSWORD=<random> make bench`. Record p95 for 24 h and 30 d Overview, and for the filtered Logs first page, and compare them with the Global Constraints targets.

- [ ] **Step 3: Handle any missed target**

Record each miss in the ledger, with the query and its `meta.source`. A fix is a ruling: either a follow-up task in this phase, if it is a clear one-line cause such as a missing rollup route, or a documented limit.

- [ ] **Step 4: Clean up**

Run `make bench-clean && make bench-down`.

### Task 5b: Per-IP rollups for top srcip/dstip (added after the Task 5 measurement)

Measured on 40 M rows: top `dstip` over 24 h had p95 331 ms (target 300 ms), and over 30 d had p95 2876 ms (target 2000 ms). Top `srcip` over 30 d was 1883 ms, at the edge. The cause is that `talkers_1h` keys on (srcip, dstip) pairs, so it is about as large as `logs` (38 M rows vs 40 M).

**Files:**
- Create: `backend/migrations/0009_ip_rollups.sql`
- Modify: `backend/internal/store/stats.go` (the dim → table map near line 133 and the source choice), `backend/internal/settings/apply.go` (`HourTables`, plus the day table's TTL), and the tests next to them

**Interfaces:**
- Produces:
  - `ips_1h(hour DateTime('UTC'), side Enum8('src'=1,'dst'=2), devid LowCardinality(String), vd LowCardinality(String), action LowCardinality(String), ip IPv6, cnt UInt64, sessions UInt64, sent_bytes UInt64, rcvd_bytes UInt64)`. Engine: SummingMergeTree, PARTITION BY toYYYYMM(hour), ORDER BY (side, hour, devid, vd, action, ip), TTL hour + 730 DAY.
  - `ips_1d`: the same columns, with `day Date` instead of `hour` and ORDER BY (side, day, devid, vd, action, ip).
  - Each table is fed from `logs` by two MVs, one for src and one for dst, with the same `type != 'unparsed'` exclusion and the same cnt/sessions/sentdelta/rcvddelta expressions as `talkers_1h_mv`.
- Consumes: the existing top-N source selection in stats.go, where a range ≤ 2 h reads raw and anything else reads 1h.

- [ ] **Step 1: Write failing tests**

- In the store integration tests, seed logs over 10 days and compare:
  - top srcip over 3 d against the raw-table result (same top-N and counts);
  - top dstip over 10 d against raw.
- Assert `meta.source`:
  - `1h` for 3 d (reading ips_1h);
  - `1d` for 10 d, with `meta.from`/`meta.to` aligned to UTC day boundaries.
- In the settings apply tests, the TTL hook alters `ips_1h` (hour_days) and `ips_1d` (hour_days, on the `day` column).

- [ ] **Step 2: Run the tests and see them fail**

Run: `make test-integration`.

- [ ] **Step 3: Implement**

- Migration 0009 is idempotent: CREATE IF NOT EXISTS, then the MVs, then a backfill INSERT … SELECT from `logs` that runs only when the table is empty.
- Routing for dims srcip/dstip:
  - a range ≤ 2 h stays raw;
  - a range ≤ 7 d uses `ips_1h` with `side`;
  - longer ranges use `ips_1d`, with the range widened to UTC day boundaries.
- Rollup-incompatible filters still force raw, as today.
- `talkers_1h` stays in place but is no longer read.
- Add `meta.source` value `1d`. Update the web type and source badge if the web displays it (grep `"1h"` in web/src).

- [ ] **Step 4: Run the tests and see them pass**

Run: `make test && make test-integration && make web-test`.

- [ ] **Step 5: Commit**

`git commit -m "perf(api): top srcip/dstip için IP başına saatlik ve günlük özet tablolar"`

### Task 6: Controller-run load and durability checks on the live stack

Every step is controller-only. The reboot step and the conntrack timer step need the user's explicit approval in chat first: they change the host or interrupt it.

- [ ] **Step 1: Sustained TCP load**

Run `make replay ARGS="-proto tcp-octet -addr 127.0.0.1:601 -eps 5000 -duration 10m -devid FGTREPLAY0000006"`.

Expected:
- `sent` equals `count()` for that devid;
- `collector_stats.dropped` stays 0;
- the collector remains healthy throughout (`docker inspect` health).

Record peak RSS from `docker stats`.

- [ ] **Step 2: UDP load**

Run the same at 5000 EPS for 2 minutes over UDP. Record `sent`, `count()` and `udp_kernel_drops`.

- [ ] **Step 3: ClickHouse outage**

1. Start replay at 2000 EPS for 120 s.
2. Run `docker compose stop clickhouse` at 20 s and `start` at 80 s.

Expected:
- `count()` equals `sent`;
- the collector goes **unhealthy** during the outage and back to healthy after (this checks Task 1);
- the spool drains.

- [ ] **Step 4: Compose down/up**

1. Set a harmless setting through the API (`retention.hour_days` 730 → 731).
2. Run `docker compose down && docker compose up -d --wait`.

Expected: the setting is still 731 and log counts are unchanged. Put it back to 730.

- [ ] **Step 5: Clean up test rows**

Delete the `FGTREPLAY%` rows using the README's DELETE statements.

- [ ] **Step 6: Conntrack timer and reboot (with approval)**

After the user approves in chat:
1. Install `kyr-conntrack-fix.timer` following `deploy/host/INSTALL.md`.
2. `sudo reboot`.
3. After boot, check that all 4 containers are healthy without manual steps, the real FortiGate's logs arrive within 2 minutes, and the settings and row counts survived.

If approval is not given, record the step as not done and mention it in the README.

### Task 7: README and documentation

**Files:**
- Modify: `README.md`, `deploy/host/INSTALL.md` (link only)

**Content to add:**

- [ ] **Step 1: API section**

- Add the settings endpoints (`GET /api/settings/schema`, `GET`/`PUT /api/settings`).
- Add the `/api/system` fields: `days_left`, `disk_cap`, `filtered_1h/24h`.
- Add a query-parameter table: `from`, `to`, `range`, `devid` (repeatable), `type`, `f=<alan>[!]:<değer>`, `q`, `limit`, `columns`, `cursor`, `dim`, `n`, `step`. Take the exact names and limits from `backend/internal/api` and `backend/internal/query`.

- [ ] **Step 2: Panel section**

One line for each page (Genel Bakış, Log Gezgini, Tehditler, Cihazlar, Ayarlar), plus the UDP warning.

- [ ] **Step 3: Operations section**

- Update procedure: `git pull` → `docker compose build` → recreate collector, then api, then web. This applies only to a live tree. Never `git checkout` a stale deploy/.
- Conntrack note, collector health meaning (unhealthy = stuck spool or dead loop), and the link to `docs/backup.md`.
- Troubleshooting: no logs arriving (conntrack, FortiGate settings), disk is filling up (disk cap, Ayarlar), API 504 (narrow the range).

- [ ] **Step 4: Measured results**

Add the Task 5 and Task 6 numbers from the ledger to the "Doğrulama" table, dated 2026-12-10. Write "yapılmadı" for anything skipped.

- [ ] **Step 5: Commit**

`git commit -m "docs: Faz 6 README (API parametreleri, panel, işletim, ölçümler)"`

### Task 8: One-command installer `install.sh` (added at the user's request)

The repo will live in a **private** GitHub repo. A fresh Ubuntu 22.04/24.04 server gets the script by copy (`scp install.sh srv:` or paste) and runs `sudo bash install.sh git@github.com:<user>/<repo>.git`.

**Files:**
- Create: `install.sh` (repo root, executable), `tests/install/run.sh` (container test harness)
- Modify: `README.md` (Kurulum section: install.sh first, the manual steps stay as "Elle kurulum"), `deploy/host/INSTALL.md` (link to install.sh)

**Behaviour, in order.** Every step is idempotent, so re-running the script on an installed server only updates and repairs; it never destroys anything.
1. Require root and Ubuntu 22.04 or 24.04 (`/etc/os-release`). Otherwise exit 1 with a Turkish message.
2. Install Docker CE plus the compose plugin from Docker's apt repo, using the INSTALL.md §1 commands, plus `git make conntrack ca-certificates curl openssl`. Skip any package that is already installed.
3. Install the sysctl file (`deploy/host/99-kyr-analyzer.conf`, after the clone) and run `sysctl --system`.
4. Repo access:
   - The repo URL is `$1` or `KYR_REPO`, required and validated as `git@github.com:<owner>/<repo>.git`.
   - The deploy key is `/root/.ssh/kyr_deploy` (ed25519), generated only if missing. The ssh config gets a `Host github-kyr` alias, the same as on the dev server.
   - Add `github.com` to known_hosts by pinning GitHub's published ed25519 host key in the script. Do NOT trust on first use blindly.
   - Test with `git ls-remote`. If that fails, print the public key, "GitHub repo → Settings → Deploy keys → Add (yazma izni gerekmez)", wait for Enter, and retry up to 3 times.
5. Clone into `KYR_DIR` (default `/opt/kyr-analyzer`). If it already exists and is a git repo with the same remote, run `git pull --ff-only`. Never reset or clean.
6. Configure `.env`:
   - If `.env` is missing, copy `.env.example` and set `CLICKHOUSE_PASSWORD=$(openssl rand -hex 16)`.
   - Never overwrite an existing `.env`, and never print its secrets.
7. Admin password:
   - If `KYR_ADMIN_PASSWORD_HASH` is empty, prompt twice with `read -s`.
   - If there is no TTY, use `KYR_ADMIN_PASSWORD`, or else generate a random password and print it once at the end.
   - Hash it the way `make admin-password` does, then write it single-quoted.
8. Run `mkdir -p data/{clickhouse,spool,caddy,logs}` and set the ownership the services need: ClickHouse runs as uid 101, the collector and api as the distroless nonroot user. Check the Dockerfiles and compose for the uids.
9. Install the conntrack timer, using the INSTALL.md commands.
10. Run `docker compose build && docker compose up -d --wait`, then the conntrack cleanup once.
11. Print a summary in Turkish:
    - the panel URL `http://<first host IP>:${WEB_PORT}`;
    - the user name;
    - the generated password, if one was generated;
    - the syslog ports;
    - a pointer to `docs/fortigate-setup.md`.

**Flags:**
- `--dry-run` prints each step's commands without executing them.
- `--no-docker-install` assumes Docker is already present.

- [ ] **Step 1: Write the test harness `tests/install/run.sh`**

It runs `install.sh --dry-run git@github.com:o/r.git` and the input-validation cases inside `docker run --rm ubuntu:24.04` with the repo mounted read-only. Assertions:
- dry-run exits 0 and lists every step;
- a bad URL (`https://x`) exits 1 with `geçersiz repo adresi`;
- a non-Ubuntu `/etc/os-release` (fake file via `KYR_OS_RELEASE`) exits 1;
- the `.env` creation function, run against a temp dir, never overwrites an existing `.env` and produces a 32-hex `CLICKHOUSE_PASSWORD`.
`shellcheck install.sh` must be clean; run it through `docker run --rm -v $PWD:/m koalaman/shellcheck:stable`.

- [ ] **Step 2: Run the harness and see it fail**

Run: `bash tests/install/run.sh`. Expected: it fails, because install.sh does not exist yet.

- [ ] **Step 3: Implement `install.sh`**

Use `set -euo pipefail`, one function per step, and a `run()` wrapper that honours `--dry-run`.

- [ ] **Step 4: Run the harness and see it pass**

Run `bash tests/install/run.sh` and the shellcheck command above. Expected: PASS, and shellcheck reports nothing.

- [ ] **Step 5: Commit**

`git commit -m "feat(ops): tek komutla kurulum betiği install.sh"`
