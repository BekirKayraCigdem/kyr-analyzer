# Faz 7 — Yönetim Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make kyr-analyzer manageable from the panel: device management with an accept mode, users with roles, a host agent for updates and backups, an update tab, backup download, HTTPS modes, and removal of the unused `talkers_1h`.

**Architecture:**
- Panel-side device data lives in a new `device_meta` table next to the collector-owned `devices` table, so panel edits never race the collector's upserts.
- The collector decides accept/reject after parsing, from a registry it reloads every 10 s.
- Users live in ClickHouse; the API keeps sessions in memory and re-checks the user cache on each request.
- Privileged work (git, docker, backup) is done only by a root host agent (bash + systemd). The API talks to it through files under `data/agent/`.
- Tasks 1–11 are code tasks for subagents. Task 12 is the controller's live deploy and verification; it needs the user's approval and sudo.

**Tech Stack:** Go 1.27 (collector, api; no new modules), ClickHouse 26.3, React + TypeScript + Vite (web), Caddy 2, Docker Compose, bash + systemd, python3 (JSON in the agent).

**Spec:** `docs/superpowers/specs/2026-12-10-faz7-yonetim-design.md` (approved). The base design is `docs/superpowers/specs/2026-12-08-kyr-analyzer-design.md`.

## Global Constraints

- All UI copy and API error messages are Turkish. API errors keep the existing shape `{"error":"..."}` (`errBody`), and success bodies keep the `envelope{Data:…}` shape.
- Roles are exactly `yonetici` and `izleyici`. Accept modes are exactly `auto` ("Herkesi kabul et", the default) and `registered` ("Yalnız kayıtlı cihazlar").
- Usernames match `^[a-z0-9._-]{3,32}$`, and login lowercases and trims the username. Passwords need at least 10 characters and use bcrypt cost 12 (`auth.HashPassword`).
- The last enabled `yonetici` can never be deleted, disabled or demoted: 409 `{"error":"son etkin yönetici kaldırılamaz"}`.
- `izleyici` on any write endpoint gets 403 `{"error":"bu işlem için yönetici yetkisi gerekir"}`.
- Anti-goal: an accepted device's log must never be lost. Rejected rows are always counted (`rejected`) and recorded in `unknown_senders`. Acceptance is never re-applied to spool replay.
- Anti-goal: the API container never gets the Docker socket, a host shell or sudo. The agent runs only the fixed jobs `check`, `update` and `backup`.
- Anti-goal: if the update build fails, running containers are untouched and the repo is reset to the previous commit.
- Migrations: `backend/migrations/0010_management.sql`, `0011_drop_talkers.sql`. Every statement must be safe to re-run (`IF NOT EXISTS` / `IF EXISTS`).
- Agent paths: host `data/agent/` (in the container `/data/agent`), with `requests/`, `jobs/`, `exports/`, `status.json`. Config is `/etc/kyr-analyzer/agent.env`.
- Backup names match `^kyr-[0-9]{8}-[0-9]{6}\.zip$`. Job ids match `^[0-9]{8}-[0-9]{6}-[a-z0-9]{6}$`.
- Go: `export PATH=$PATH:/usr/local/go/bin`. Unit tests: `make test`. Integration: `make test-integration`, then `docker compose -f docker-compose.test.yml down -v`. Web: `make web-test`, `make web-build`.
- Subagents never run `docker compose` without `-f docker-compose.test.yml`, never use sudo, never touch `/etc`, systemd or the live stack. The working tree is the live deployment: editing `docker-compose.yml`, the Caddyfile or `deploy/` files is fine, applying them is not.

## Review Focus

1. A device blocked while its accepted logs sit in the spool: on replay those logs must still be written (Task 3 test `TestPipeline_ReplayIgnoresAcceptance`).
2. Collector starts in `registered` mode while ClickHouse is down, so the registry is not loaded yet: accept everything rather than reject (Task 3 test `TestAccept_NilRegistryAcceptsAll`).
3. A user typing "Admin " at login must reach `admin` (Task 2 test `TestLogin_NormalizesUsername`).
4. Path traversal in the backup name or job id (`../x`, `%2e%2e`, an absolute path) gets 400 and never opens a file (Task 8 test `TestBackupDownload_RejectsTraversal`).
5. The agent must not read a half-written request: the API writes `*.tmp` then renames, and the agent ignores `*.tmp` (Task 8 test `TestRequest_AtomicRename`, Task 7 case `ignores-tmp`).

---

### Task 1: Migrations 0010/0011 and `talkers_1h` removal

**Files:**
- Create: `backend/migrations/0010_management.sql`, `backend/migrations/0011_drop_talkers.sql`
- Modify: `backend/internal/settings/apply.go:29` (HourTables), `backend/internal/store/stats.go:130` (comment), `backend/internal/store/clickhouse.go` (InsertStats gets `rejected`), `backend/internal/model/device.go` (Stats.Rejected), `backend/internal/ingest/counters.go` (Rejected)
- Test: `backend/internal/store/migrate0010_test.go` (integration build tag, same as `migrate0008_test.go`)

**Interfaces:**
- Produces tables:
  - `device_meta(devid String, source_ip IPv6, devname String, note String, status Enum8('active'=1,'blocked'=2), origin Enum8('auto'=1,'manual'=2), updated_at DateTime64(3,'UTC'))`, ReplacingMergeTree(updated_at), ORDER BY devid.
  - `users(username String, password_hash String, role Enum8('yonetici'=1,'izleyici'=2), disabled UInt8, deleted UInt8, created_at DateTime64(3,'UTC'), updated_at DateTime64(3,'UTC'), password_changed_at DateTime64(3,'UTC'), last_login DateTime64(3,'UTC'))`, ReplacingMergeTree(updated_at), ORDER BY username.
  - `unknown_senders(day Date, source_ip IPv6, devid String, devname SimpleAggregateFunction(anyLast, String), cnt SimpleAggregateFunction(sum, UInt64), first_seen SimpleAggregateFunction(min, DateTime64(3,'UTC')), last_seen SimpleAggregateFunction(max, DateTime64(3,'UTC')), sample SimpleAggregateFunction(anyLast, String))`, AggregatingMergeTree, ORDER BY (day, source_ip, devid), TTL day + INTERVAL 30 DAY.
  - `collector_stats.rejected UInt64 DEFAULT 0`.
- Produces: `model.Stats.Rejected uint64`, `ingest.Counters.Rejected atomic.Uint64` (in Snapshot and Delta).
- 0011: `DROP VIEW IF EXISTS` for every MV that feeds `talkers_1h` (find the names in 0003/0006), then `DROP TABLE IF EXISTS talkers_1h`.

- [ ] **Step 1: Write the failing integration test `TestMigrate0010_0011`.** It runs `store.Migrate` twice on the test CH and asserts: the three tables exist with the columns above; `collector_stats` has `rejected`; `talkers_1h` and its MVs are gone; the second run applies nothing and returns no error. Add a unit test that `settings.HourTables` does not contain `talkers_1h`, and extend the existing InsertStats test so `Rejected` round-trips.
- [ ] **Step 2: Run it and see it fail.** `make test-integration` → FAIL (tables missing).
- [ ] **Step 3: Write both migrations, drop `talkers_1h` from HourTables and the stats.go comment, and add the Rejected field and column through Counters → Stats → InsertStats.**
- [ ] **Step 4: Run the tests and see them pass.** `make test && make test-integration`, then `down -v` → PASS.
- [ ] **Step 5: Commit** `feat(store): migration 0010 (device_meta, users, unknown_senders, rejected) ve 0011 (talkers_1h kaldırıldı)`.

### Task 2: Users, roles and the auth rework

**Files:**
- Modify: `backend/internal/auth/auth.go`, `backend/internal/auth/auth_test.go`, `backend/internal/api/router.go`, `backend/internal/api/handlers.go` (login, me), `backend/cmd/api/main.go`
- Create: `backend/internal/auth/users.go` (types, cache, rules), `backend/internal/store/users.go` + `users_integration_test.go`, `backend/internal/api/users.go` + `users_test.go`

**Interfaces:**
- Produces in package `auth`:
  - `type Role string`; `const RoleAdmin Role = "yonetici"`, `RoleViewer Role = "izleyici"`.
  - `type User struct { Username, PasswordHash string; Role Role; Disabled bool; CreatedAt, PasswordChangedAt, LastLogin time.Time }`.
  - `type UserStore interface { ListUsers(ctx) ([]User, error); PutUser(ctx, User) error; DeleteUser(ctx, username string) error; TouchLogin(ctx, username string, at time.Time) error }`. ListUsers returns non-deleted users only. DeleteUser writes a `deleted=1` row.
  - `func New(cfg Config, users UserStore, now func() time.Time) *Auth`. `Config` loses `User`/`PasswordHash`; `SessionTTL` and `Secure` stay.
  - `func (a *Auth) EnsureBootstrap(ctx, username, passwordHash string) (created bool, err error)`: creates a `yonetici` only when ListUsers is empty.
  - `func (a *Auth) RefreshUsers(ctx) error`; `func (a *Auth) Run(ctx)` refreshes every 30 s.
  - `func (a *Auth) Login(ctx, user, pass, clientIP string) (token string, err error)`: lowercases and trims; a disabled user gets ErrInvalid.
  - `func (a *Auth) DropSessions(username string)`.
  - `func (a *Auth) Middleware(next) http.Handler`: valid means the token exists and is not expired, the user is in the cache and not disabled, and the session was issued at or after `PasswordChangedAt`. It puts the User into the request context.
  - `func FromContext(ctx) (User, bool)`; `func (a *Auth) RequireAdmin(next) http.Handler` (Middleware plus a role check; 403 with the Global Constraints message).
  - `func GeneratePassword() string`: 16 chars from `[A-Za-z0-9]` via crypto/rand.
  - `func LastAdminViolation(users []User, target string, newRole Role, disable, del bool) bool`.
- Produces `store.UserStore` (`func NewUserStore(conn driver.Conn) *UserStore`), which implements `auth.UserStore` on the writer connection.
- API routes:
  - `GET /api/auth/me` → `{"username","role"}`.
  - `POST /api/auth/password` `{"old","new"}` → 204. Wrong old → 400 `mevcut parola hatalı`. Short new → 400 `parola en az 10 karakter olmalı`. On success: set `password_changed_at` = now, drop the user's other sessions, and issue a fresh cookie.
  - `GET /api/users` (admin) → `[{username, role, disabled, created_at, last_login}]`.
  - `POST /api/users` `{username, role, password?}` → 201 `{"password": "<generated>"}` when password was empty, else 201 `{}`. Bad name → 400. Exists → 409 `kullanıcı zaten var`.
  - `PATCH /api/users/{name}` `{role?, disabled?}` → 204, then DropSessions.
  - `POST /api/users/{name}/reset-password` → 200 `{"password"}`, then DropSessions.
  - `DELETE /api/users/{name}` → 204, then DropSessions.
  - Unknown user → 404 `kullanıcı bulunamadı`.
  - JSON bodies use the existing 415 Content-Type check and `maxBody`.
- `PUT /api/settings` becomes RequireAdmin.
- CLI `/api reset-password <username>` prints `yeni parola: <pw>` and sets `password_changed_at`; exit 1 with a Turkish message if the user is missing.
- `cmd/api/main.go`: after migrations are ready, run EnsureBootstrap from `KYR_ADMIN_USER`/`KYR_ADMIN_PASSWORD_HASH` and the first RefreshUsers; only then does `Ready` turn true. Start `a.Run`.

- [ ] **Step 1: Write the failing auth unit tests** (fake UserStore):
  - `TestLogin_NormalizesUsername`: "Admin " → ok.
  - `TestLogin_DisabledUserRejected`.
  - `TestMiddleware_RoleChangeTakesEffectAfterRefresh`: PutUser to `izleyici` + RefreshUsers → RequireAdmin gives 403 on the same token.
  - `TestMiddleware_PasswordChangedInvalidatesOlderSessions`.
  - `TestDropSessions`.
  - `TestEnsureBootstrap_OnlyWhenEmpty`.
  - `TestLastAdminViolation` (table: delete, disable or demote the only admin → true; with two admins → false; a viewer target → false).
  - The rate limiter test still passes unchanged.
- [ ] **Step 2: Write the failing API tests:**
  - `TestUsersCRUD`.
  - `TestUsers_LastAdmin409`.
  - `TestViewerGets403OnEveryWrite`: loop over `PUT /api/settings`, `POST /api/users`, `PATCH /api/users/x`, `DELETE /api/users/x`, `POST /api/users/x/reset-password`. Tasks 4 and 8 append their routes to this list.
  - `TestMe_ReturnsRole`.
  - `TestChangePassword`.
  - Plus integration `TestUserStore_RoundTrip` (Put, List, Delete hides the user, TouchLogin).
- [ ] **Step 3: Run them and see them fail.** `make test` → FAIL.
- [ ] **Step 4: Implement** auth/users.go, the auth.go changes, store/users.go, api/users.go, the router wiring, the main.go bootstrap and the CLI.
- [ ] **Step 5: Run the tests and see them pass.** `make test && make test-integration`, then `down -v` → PASS.
- [ ] **Step 6: Commit** `feat(auth): çok kullanıcı, yonetici/izleyici rolleri, kullanıcı yönetimi uçları`.

### Task 3: Collector accept mode, rejected counter, unknown senders

**Files:**
- Create: `backend/internal/model/registry.go`, `backend/internal/ingest/accept.go` + `accept_test.go`
- Modify: `backend/internal/ingest/pipeline.go` (flush order, SetRegistry, SetAcceptMode, DrainUnknown), `backend/internal/store/clickhouse.go` (LoadRegistry, InsertUnknownSenders), `backend/internal/settings/defs.go` (new def), `backend/cmd/collector/main.go` (hook, 10 s registry loop, drain in the stats loop), `backend/internal/store/system.go` (rejected_1h/24h)

**Interfaces:**
- `model.DeviceRegistry { Active, Blocked map[string]struct{}; ActiveIPs, BlockedIPs map[netip.Addr]struct{} }`.
  - Active = every `devices` devid plus `device_meta` rows with status active.
  - Blocked = `device_meta` status blocked (blocked wins over Active).
  - ActiveIPs = source_ip of every active record from both tables (unmapped from v6).
  - BlockedIPs = source_ip of blocked `ip:` records only.
- `func accept(mode string, reg *model.DeviceRegistry, l *model.Log) bool`, with this exact rule:
  - `reg == nil` → true.
  - devid set: blocked → false; mode auto → true; otherwise Active.
  - devid empty: IP in BlockedIPs → false; auto → true; otherwise IP in ActiveIPs.
- `model.UnknownSender { Day time.Time; SourceIP netip.Addr; DevID, DevName string; Count uint64; FirstSeen, LastSeen time.Time; Sample string }`. Sample is the first 200 bytes of Raw.
- Pipeline:
  - `func (p *Pipeline) SetAcceptMode(mode string)` and `func (p *Pipeline) SetRegistry(r *model.DeviceRegistry)`, both atomic.
  - `func (p *Pipeline) DrainUnknown() []model.UnknownSender`, mutex-guarded and keyed by (day, source_ip, devid).
  - New flush order: parse → count → accept (rejected rows are dropped, counted in `Rejected` and recorded as unknown) → trackDevices(accepted only) → applyOptions → insert. `replayOne` does NOT call accept.
- `func (w *Writer) LoadRegistry(ctx) (*model.DeviceRegistry, error)`; `func (w *Writer) InsertUnknownSenders(ctx, []model.UnknownSender) error`.
- Setting def: `{Key: "devices.accept_mode", Module: "devices", Label: "Cihaz kabul modu", Help: "Yalnız kayıtlı cihazlar seçilirse kayıtsız göndericilerin logları saklanmaz; sayılır ve Cihazlar sayfasında listelenir.", Kind: KindEnum, Default: "auto", Enum: [{"auto","Herkesi kabul et"},{"registered","Yalnız kayıtlı cihazlar"}]}`, with a Local ingest hook calling SetAcceptMode.
- `/api/system` counters gain `rejected` in last_1h/last_24h (the same path as `filtered`).

- [ ] **Step 1: Write the failing unit tests:**
  - `TestAccept_Table`: the 6 cells of spec §7.1 plus devid-less from a registered IP / an unregistered IP / a blocked IP record, and a registered devid from a different IP.
  - `TestAccept_NilRegistryAcceptsAll`.
  - `TestPipeline_RejectedCountedAndUnknownRecorded`.
  - `TestPipeline_RejectedNotTracked`: a rejected devid never reaches UpsertDevices.
  - `TestPipeline_ReplayIgnoresAcceptance`: spool a batch, block the device, replay → written.
  - `TestDrainUnknown_Aggregates` (two rows from the same sender → count 2, first ≤ last, a single sample).
- [ ] **Step 2: Write the failing integration test `TestLoadRegistry`** (devices + device_meta active/blocked + an `ip:` record → maps as defined) and `TestInsertUnknownSenders` (two inserts → grouped sum).
- [ ] **Step 3: Run them and see them fail.**
- [ ] **Step 4: Implement.** In the collector main, run a goroutine that does LoadRegistry → SetRegistry every 10 s. On error it logs and keeps the previous registry.
- [ ] **Step 5: Run the tests and see them pass.** `make test`, `make test-integration`, then `down -v`.
- [ ] **Step 6: Commit** `feat(collector): cihaz kabul modu, reddedilen sayacı, kayıtsız göndericiler`.

### Task 4: Device management API

**Files:**
- Create: `backend/internal/store/devadmin.go` + `devadmin_integration_test.go`, `backend/internal/api/devices.go` + `devices_test.go`
- Modify: `backend/internal/store/devices.go` (list merges device_meta), `backend/internal/api/router.go`

**Interfaces:**
- `store.DeviceRow` gains `Note, Status, Origin, KeyType string`. KeyType is `devid` or `ip`; a devid with the prefix `ip:` is an IP record. The list is `devices` FULL OUTER JOIN `device_meta FINAL` on devid: a meta-only row (manual, not yet seen) has zero stats, and a non-empty meta devname overrides the collector's. Origin is `auto` for collector-only rows.
- `store.DeviceAdmin` (`func NewDeviceAdmin(conn driver.Conn) *DeviceAdmin`) on the writer connection:
  - `Get(ctx, devid) (store.DeviceMeta, bool, error)`, which also reports existence in `devices`.
  - `Put(ctx, store.DeviceMeta) error`, where `DeviceMeta{DevID, SourceIP, DevName, Note, Status, Origin}`.
  - `Delete(ctx, devid string) error`: `ALTER TABLE devices DELETE WHERE devid=?` and the same for `device_meta`, async.
  - `Purge(ctx, devid string, sourceIP netip.Addr) error`: devid records run `ALTER TABLE t DELETE WHERE devid=?` for `logs, events_1m, events_1h, apps_1h, countries_1h, threats_1h, ips_1h, ips_1d`. `ip:` records run only `ALTER TABLE logs DELETE WHERE source_ip=? AND devid=''`. All with `mutations_sync=0`.
- `store.Reader.UnknownSenders(ctx) ([]model.UnknownSender, error)`: last 30 days, grouped across days, ordered by last_seen desc, limit 500.
- Routes:
  - `GET /api/devices` (shape extended).
  - `GET /api/devices/unknown`.
  - `POST /api/devices` `{devid?, source_ip?, devname, note}` → 201 `{"devid"}`. Neither given → 400 `cihaz kimliği veya kaynak IP gerekli`. Invalid IP → 400. Existing → 409 `cihaz zaten kayıtlı`. Origin is manual and status active.
  - `PATCH /api/devices/{devid}` `{devname?, note?, status?}` → 204. Unknown → 404 `cihaz bulunamadı`. A bad status → 400.
  - `DELETE /api/devices/{devid}` → 204. With `?purge=1&confirm=<devid>` → 202 after Delete+Purge. Purge with a wrong or missing confirm → 400 `onay için cihaz kimliğini yazın`.
  - Every write is RequireAdmin, and these routes join `TestViewerGets403OnEveryWrite`.
  - `{devid}` is URL-decoded by ServeMux, and `ip:` ids contain `:`, so the tests use `url.PathEscape`.

- [ ] **Step 1: Write the failing tests:**
  - API (fake DeviceAdmin): `TestDevicesCreate` (devid, ip-only → `ip:192.168.1.254`, 400s, 409), `TestDevicesPatch`, `TestDevicesDeletePurgeConfirm`, the viewer 403 additions.
  - Integration: `TestDeviceList_MergesMeta` (a meta-only row appears; meta devname wins; a blocked status shows), `TestDeviceAdmin_PurgeIssuesMutations` (assert `system.mutations` has entries for each table), `TestUnknownSenders`.
- [ ] **Step 2: Run them and see them fail.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run the tests and see them pass.** `make test`, `make test-integration`, then `down -v`.
- [ ] **Step 5: Commit** `feat(api): cihaz ekleme, düzenleme, engelleme, silme ve kayıtsız gönderici listesi`.

### Task 5: Web — roles, users page, change password

**Files:**
- Create: `web/src/app/useMe.ts` (query `["me"]` → `{username, role}`, `isAdmin`), `web/src/features/users/UsersPage.tsx` + `users.test.tsx`, `web/src/features/account/ChangePasswordDialog.tsx`
- Modify: `web/src/api/client.ts` (`apiPatch`, `apiDelete`, and `apiPost` returning the parsed body when present), `web/src/api/types.ts`, `web/src/app/router.tsx` (`settings/users`), `web/src/components/TopBar.tsx` (user menu: name, role, "Parolamı değiştir", "Çıkış"), `web/src/features/settings/SettingsPage.tsx` (tabs: "Genel", "Kullanıcılar" for admin only, "Yedekler" placeholder filled by Task 9; the form is read-only with the save button hidden for `izleyici`)

**Interfaces:**
- Consumes the Task 2 routes.
- Produces `useMe()` and `function AdminOnly({children})` (renders nothing for a viewer), used by Tasks 6 and 9.
- UsersPage copy: columns "Kullanıcı", "Rol", "Durum", "Son giriş"; buttons "Kullanıcı ekle", "Rolü değiştir", "Devre dışı bırak" / "Etkinleştir", "Parolayı sıfırla", "Sil". A generated or reset password shows once in a dialog titled "Yeni parola (bir kez gösterilir)" with a copy button. A 409 shows the API message.

- [ ] **Step 1: Write the failing tests:**
  - `UsersPage lists users and adds one showing generated password`.
  - `viewer does not see Kullanıcılar tab nor settings save button`.
  - `ChangePasswordDialog shows API error on wrong old password`.
  - `TopBar shows username and role`.
- [ ] **Step 2: Run them and see them fail.** `make web-test`.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run `make web-test && make web-build` and see them pass.**
- [ ] **Step 5: Commit** `feat(web): kullanıcılar sayfası, rol farkındalığı, parola değiştirme`.

### Task 6: Web — device management

**Files:**
- Modify: `web/src/features/devices/DevicesPage.tsx`, `DeviceTable.tsx`, `useDevices.ts`, `devices.test.tsx`, `web/src/api/types.ts`
- Create: `web/src/features/devices/DeviceDialog.tsx` (add/edit), `DeleteDeviceDialog.tsx`, `UnknownSenders.tsx`, `AcceptModeControl.tsx`

**Interfaces:**
- Consumes the Task 4 routes, `devices.accept_mode` through the existing `PUT /api/settings`, and `useMe`/`AdminOnly` from Task 5.
- Copy:
  - Status badges "Etkin" / "Engelli"; origin "Otomatik" / "Elle".
  - Buttons "Cihaz ekle", "Düzenle", "Engelle" / "Engeli kaldır", "Sil".
  - The unknown senders table is titled "Kayıtsız göndericiler", with buttons "Ekle" (adds with devid, or the IP when devid is empty, plus devname) and "Engelle" (adds as status blocked).
  - Accept mode is a select labelled "Kabul modu". Switching to `registered` with zero active records opens a confirm: "Kayıtlı cihaz yok; tüm loglar reddedilecek. Devam edilsin mi?".
- Delete dialog:
  - Two radio options: "Yalnız kaydı sil (geçmiş loglar kalır)" and "Kaydı ve tüm geçmiş verisini sil".
  - The second shows an input "Onay için cihaz kimliğini yazın" and stays disabled until it matches.
  - In `auto` mode the dialog adds the note "Cihaz log göndermeye devam ederse yeniden kaydolur. Engellemek ister misiniz?" with an "Engelle" shortcut.
  - For an `ip:` record the purge option adds "Yalnız ham loglar silinir; özetlerde kaynak IP tutulmaz."

- [ ] **Step 1: Write the failing tests:**
  - `adds a device by IP only`.
  - `delete with purge requires typing devid`.
  - `unknown sender Ekle posts devid or ip`.
  - `switching to registered with no devices asks confirmation`.
  - `viewer sees no write buttons`.
- [ ] **Step 2: Run them and see them fail.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run `make web-test && make web-build` and see them pass.**
- [ ] **Step 5: Commit** `feat(web): cihaz yönetimi, kabul modu ve kayıtsız göndericiler`.

### Task 7: Host agent

**Files:**
- Create: `deploy/host/kyr-agent.sh`, `deploy/host/kyr-agent.service`, `deploy/host/kyr-agent.path`, `deploy/host/kyr-agent-check.service`, `deploy/host/kyr-agent-check.timer`, `deploy/host/agent.env.example`, `tests/agent/run.sh`
- Modify: `install.sh` (install the units, write `/etc/kyr-analyzer/agent.env`, create `data/agent/{requests,jobs,exports}` with `requests` owned by the API UID 1000 and mode 0755), `tests/install/run.sh` (new dry-run assertions), `docker-compose.yml` (api: `./data/agent:/data/agent`, env `KYR_AGENT_DIR=/data/agent`), `deploy/host/INSTALL.md` (manual agent install for an existing host)

**Interfaces:**
- `kyr-agent.sh <process|check-timer>`. It reads config from `${KYR_AGENT_ENV:-/etc/kyr-analyzer/agent.env}`:
  - `KYR_DIR`, `KYR_BRANCH=main`, `KYR_GIT_USER` (the repo owner), `KYR_API_UID=1000`, `KYR_KEEP_JOBS=20`, `KYR_KEEP_EXPORTS=7`.
  - Tests override `PATH` to put fake `docker`, `make` and `runuser` first, and point `KYR_DIR` at a temp repo with a bare "origin".
- `process`:
  - Take a lock (`flock` on `data/agent/.lock`). If it is held, exit 0; the path unit retriggers.
  - For each `requests/*.json` (sorted, `*.tmp` ignored): parse with `python3 -I`; job must be in {check, update, backup}, else record a failed job "bilinmeyen iş"; then delete the request.
  - Run the job with output in `jobs/<id>.log` (id = the request file's base name; invalid ids are rejected).
  - Update `status.json` atomically (tmp + mv, mode 0644).
  - Prune jobs to KEEP_JOBS.
- `check-timer`: run `check` as a job without a log entry in `last_jobs`, and refresh `agent_heartbeat`.
- Git always runs as `runuser -u "$KYR_GIT_USER" -- git -C "$KYR_DIR" …`; docker and make run as root.
- Job `check`: `fetch origin $BRANCH` → `current`, `remote`, `behind`, `commits[]` (≤50, `%h|%cI|%s`), `last_check`.
- Job `update`:
  1. Refuse if tracked files are dirty (`status --porcelain --untracked-files=no` non-empty) → failed "çalışma ağacında kaydedilmemiş değişiklik var".
  2. Refuse if not fast-forwardable → failed "dal ileri sarılamıyor".
  3. Record `prev`, then `pull --ff-only`, then `docker compose build api collector web`.
  4. On build failure: `reset --hard $prev` → failed "derleme başarısız; önceki sürüme dönüldü".
  5. Then `docker compose up -d --no-deps --force-recreate --wait collector` → `deploy/host/kyr-conntrack-fix.sh` → the same for `api` → the same for `web`.
  6. Any wait failure → failed "sağlık beklemesi başarısız: <servis>", no rollback.
  7. Run a final `check`.
- Job `backup`: `make -C $KYR_DIR backup KEEP=$KYR_KEEP_EXPORTS` → copy the newest `data/clickhouse/backups/kyr-*.zip` to `data/agent/exports/` (mode 0644), prune exports to KEEP.
- `status.json` keys exactly: `agent_version, agent_heartbeat, current{hash,date,subject}, remote{hash,date,subject}, behind, commits[{hash,date,subject}], last_check{at,ok,error}, running{job,id,started,requested_by}|null, last_jobs[{id,job,ok,started,finished,requested_by,prev,new,error}]` (newest first, ≤20). Times are RFC 3339 UTC.
- Units:
  - `kyr-agent.path`: `PathChanged=` and `DirectoryNotEmpty=` on `<KYR_DIR>/data/agent/requests`.
  - `kyr-agent.service`: Type=oneshot, `ExecStart=<KYR_DIR>/deploy/host/kyr-agent.sh process`.
  - `kyr-agent-check.timer`: `OnBootSec=2min`, `OnUnitActiveSec=6h`.
  - install.sh substitutes `<KYR_DIR>`.

- [ ] **Step 1: Write the failing `tests/agent/run.sh`.** It uses the same `ok`/`FAIL` reporting as `tests/install/run.sh` and covers these cases: `check-behind-2`, `update-ok` (fake docker records the call order collector → conntrack → api → web), `update-dirty-refused`, `update-untracked-allowed`, `update-build-fails-resets`, `update-wait-fails-no-rollback`, `unknown-job`, `bad-json`, `ignores-tmp`, `busy-lock`, `backup-copies-and-prunes`, `status-json-valid` (python json.load + required keys), `jobs-pruned-to-20`, `ownership-unchanged` (repo files keep the owner uid).
- [ ] **Step 2: Run it and see it fail.** `bash tests/agent/run.sh` → FAIL.
- [ ] **Step 3: Implement the script and units, then the install.sh and compose changes.**
- [ ] **Step 4: Run** `bash tests/agent/run.sh`, `bash tests/install/run.sh`, `shellcheck deploy/host/kyr-agent.sh install.sh` and `docker compose config -q`; all must pass.
- [ ] **Step 5: Commit** `feat(deploy): host güncelleme/yedek ajanı (systemd path + timer)`.

### Task 8: Update and backup API

**Files:**
- Create: `backend/internal/agent/agent.go` + `agent_test.go`, `backend/internal/api/update.go` + `update_test.go`
- Modify: `backend/internal/api/router.go`, `backend/cmd/api/main.go` (`KYR_AGENT_DIR`, default `/data/agent`), `backend/internal/config` (the new env var)

**Interfaces:**
- Package `agent`:
  - `type Client struct { Dir string; Now func() time.Time }`.
  - `type Status` mirrors the `status.json` keys from Task 7 with json tags.
  - `var ErrNoAgent, ErrBusy, ErrBadName error`.
  - `func (c *Client) Status() (Status, error)`: ErrNoAgent when the file is missing or `agent_heartbeat` is older than 7 h.
  - `func (c *Client) Request(job, user string) (id string, err error)`: job must be one of check/update/backup. ErrBusy when `running != nil` or any `requests/*.json` exists. Writes `requests/<id>.json.tmp`, then renames it to `<id>.json`, with body `{"job","requested_by","at"}`.
  - `func (c *Client) JobLog(id string) ([]byte, error)`: last 64 KiB; ErrBadName when the id regex fails.
  - `func (c *Client) Backups() ([]Backup, error)`, where `Backup{Name string; Size int64; Created time.Time}` and the list is newest first.
  - `func (c *Client) OpenBackup(name string) (*os.File, os.FileInfo, error)`: ErrBadName unless the regex matches; it joins only the base name.
- Routes:
  - `GET /api/update/status` (all roles).
  - `POST /api/update/check` and `POST /api/update/apply` (admin) → 202 `{"job":id}`. ErrBusy → 409 `başka bir işlem sürüyor`. ErrNoAgent → 503 `Güncelleme ajanı kurulu değil veya çalışmıyor`.
  - `GET /api/update/jobs/{id}/log` (all roles, text/plain).
  - `GET /api/backups` (admin), `POST /api/backups` (admin, 202/409/503).
  - `GET /api/backups/{name}` (admin): `application/zip`, `Content-Disposition: attachment; filename="<name>"`, served with `http.ServeContent`. The router's global `Cache-Control: no-store` stays.
  - The writes join `TestViewerGets403OnEveryWrite`, and so do `GET /api/backups` and `GET /api/backups/{name}`.

- [ ] **Step 1: Write the failing tests** (temp dir):
  - `TestStatus_NoFileOrStaleIsNoAgent`.
  - `TestRequest_AtomicRename` (no `.tmp` left; body fields; id matches the regex).
  - `TestRequest_BusyWhenRunningOrPending`.
  - `TestBackupDownload_RejectsTraversal` (`../x`, `kyr-1.zip`, `/etc/passwd`, `%2e%2e%2fkyr-20261210-120000.zip` → 400, no open).
  - `TestBackupDownload_ServesZip`.
  - `TestJobLog_Tail64K`.
  - API status codes 202/409/503 and the viewer 403s.
- [ ] **Step 2: Run them and see them fail.** **Step 3: Implement.** **Step 4: Run** `make test` → PASS.
- [ ] **Step 5: Commit** `feat(api): güncelleme ve yedek uçları (host ajanı istemcisi)`.

### Task 9: Web — Güncelleme page and Yedekler tab

**Files:**
- Create: `web/src/features/update/UpdatePage.tsx` + `update.test.tsx`, `web/src/features/settings/BackupsTab.tsx`
- Modify: `web/src/app/router.tsx` (`update`), `web/src/components/Sidebar.tsx` ("Güncelleme" after "Ayarlar"), `web/src/features/settings/SettingsPage.tsx` (fill the "Yedekler" tab), `web/src/api/types.ts`

**Interfaces:**
- Consumes the Task 8 routes and `AdminOnly`.
- Layout follows the text sketch in spec §7.4:
  - "Kurulu sürüm", "Son sürüm", a "Denetle" button with "son denetim: <relative>", "<n> yeni değişiklik:" and the commit list.
  - When behind = 0: "Güncel".
  - A "Güncelle" button with the note "Güncelleme sırasında panel ~1–3 dk erişilemez; loglar kaybolmaz." and a confirm dialog.
  - "Son işlemler" rows: time, job ("denetim" / "güncelleme" / "yedek"), "başarılı" / "başarısız", user, prev → new, and a "günlük" link opening the log in a drawer.
- While `running` is set, or after apply until a new last_jobs entry with that id appears: poll status every 2 s and show the log tail every 2 s.
  - Network errors or 502/503 from the API show "Yeniden bağlanıyor…" and keep polling.
  - A 401 goes to login (the existing handler).
  - On success: "Güncelleme tamamlandı. Yeni sürümü yüklemek için sayfayı yenileyin." with a "Sayfayı yenile" button.
- With ErrNoAgent (503): "Güncelleme ajanı kurulu değil veya çalışmıyor. Kurulum: deploy/host/INSTALL.md" and disabled buttons.
- Yedekler tab (admin):
  - A "Şimdi yedek al" button; the table "Ad", "Boyut", "Tarih", "İndir" (a plain `<a href download>` to `/api/backups/<name>`).
  - The note "Geri yükleme komut satırından yapılır: docs/backup.md".

- [ ] **Step 1: Write the failing tests:**
  - `shows behind commits and Güncelle for admin`.
  - `viewer sees status but no buttons`.
  - `apply polls and shows reconnecting on network error then success`.
  - `no agent shows install hint`.
  - `backups tab lists and links download`.
- [ ] **Step 2: Run them and see them fail.** **Step 3: Implement.** **Step 4: Run** `make web-test && make web-build` → PASS.
- [ ] **Step 5: Commit** `feat(web): güncelleme sayfası ve yedekler sekmesi`.

### Task 10: HTTPS modes

**Files:**
- Modify: `web/Caddyfile` (common site body becomes a snippet `(app)`; the last line is `import /etc/caddy/modes/{$KYR_TLS_MODE:off}.caddy`), `web/Dockerfile` (copy `web/caddy/modes/`), `docker-compose.yml` (web: `environment: KYR_TLS_MODE: ${KYR_TLS_MODE:-off}`, `KYR_TLS_DOMAIN: ${KYR_TLS_DOMAIN:-}`, `KYR_TLS_EMAIL: ${KYR_TLS_EMAIL:-}`; ports add `"${WEB_TLS_PORT:-443}:443"`), `backend/internal/config` (CookieSecure default derives from the TLS mode), `install.sh` + `tests/install/run.sh` (`--tls off|internal|acme`, `--domain`, `--email`), `.env.example`
- Create: `web/caddy/modes/off.caddy` (`:80 { import app }`), `internal.caddy` (`{$KYR_TLS_DOMAIN} { tls internal; import app }` plus `:80 { redir https://{$KYR_TLS_DOMAIN}{uri} permanent }`), `acme.caddy` (`{$KYR_TLS_DOMAIN} { tls {$KYR_TLS_EMAIL}; import app }`)

**Interfaces:**
- `config`: if `KYR_COOKIE_SECURE` is set, use it; otherwise CookieSecure = (`KYR_TLS_MODE` is `internal` or `acme`).
- install.sh:
  - `--tls internal` without `--domain` defaults the domain to the first address of `hostname -I`.
  - `--tls acme` requires both `--domain` and `--email`, else it exits with "acme için --domain ve --email gerekli".
  - It writes the three variables into `.env` only when they are missing.

- [ ] **Step 1: Write the failing tests:**
  - Go `TestCookieSecureDerivation` (unset + off → false; unset + internal → true; explicit false + acme → false).
  - install dry-run cases `tls-internal-default-domain`, `tls-acme-requires-domain-email`.
  - A Caddy validation step: `docker run --rm -e KYR_TLS_MODE=<m> -e KYR_TLS_DOMAIN=kyr.test -e KYR_TLS_EMAIL=a@kyr.test -v $PWD/web/Caddyfile:/etc/caddy/Caddyfile:ro -v $PWD/web/caddy/modes:/etc/caddy/modes:ro caddy:2 caddy validate --config /etc/caddy/Caddyfile` for m in off, internal, acme. Use the same Caddy image tag as `web/Dockerfile`.
- [ ] **Step 2: Run them and see them fail.** **Step 3: Implement.** **Step 4: Run** `make test`, `bash tests/install/run.sh` and the three validations → PASS.
- [ ] **Step 5: Commit** `feat(deploy): HTTPS modları (kapalı, iç sertifika, Let's Encrypt)`.

### Task 11: Documentation

**Files:**
- Modify: `README.md`, `deploy/host/INSTALL.md`, `.env.example`, `docs/backup.md`

Content, all Turkish:
- **Cihazlar:** the accept modes and table from spec §7.1, the unknown senders list, and the delete options.
- **Kullanıcılar ve roller:** `.env` admin is used only on the first start; `docker compose exec api /api reset-password <kullanıcı>`.
- **Güncelleme:** how the agent works, its install on an existing host (copy the units, write agent.env with the repo owner, `systemctl enable --now kyr-agent.path kyr-agent-check.timer`), what happens on build or health failure, and that untracked files do not block.
- **Yedekler:** panel backup and download.
- **HTTPS:** the three modes; trusting Caddy's internal root (`docker compose exec web cat /data/caddy/pki/authorities/local/root.crt`); behind your own reverse proxy use `KYR_TLS_MODE=off` + `KYR_COOKIE_SECURE=true`.
- **API table:** every new endpoint with its role.
- Remove `talkers_1h` mentions.

- [ ] **Step 1: Write the docs.** **Step 2: Check** that every new route in `router.go` appears in the README API table (`grep`). **Step 3: Commit** `docs: Faz 7 README ve kurulum belgeleri`.

### Task 12: Live deploy and verification (controller only)

Not for subagents. Steps that need sudo or touch the live stack.

- [ ] **Step 1:** Deploy faz-7 with the standard order: build, collector `--wait`, conntrack, api, web. Verify:
  - migrations 0010/0011 applied and `talkers_1h` gone;
  - the bootstrap admin can log in;
  - real flow continues with `rejected` = 0 in `auto` mode.
- [ ] **Step 2:** With the user's approval, install the agent on this host: units, `/etc/kyr-analyzer/agent.env` with `KYR_GIT_USER=kayra`, `data/agent` dirs. Then press "Denetle" in the panel and verify `status.json`.
- [ ] **Step 3:** Add an `izleyici` user and verify its writes get 403 and its buttons are hidden. Change a role and check the effect within 30 s.
- [ ] **Step 4:** Accept mode:
  1. Switch to `registered`.
  2. Verify 192.168.1.254 (devid-less) is rejected, counted and listed, while the FortiGate is still written.
  3. Add 192.168.1.254 by IP from the list; verify it is accepted within 10 s.
  4. Block the FortiGate for ≤1 min; verify rejection.
  5. Unblock it, delete the test IP record, and return to `auto`.
- [ ] **Step 5:** Run a panel backup, download it and check the zip size matches.
- [ ] **Step 6:** With the user's approval, push a docs-only test commit to GitHub, then press "Güncelle" in the panel while sending 1000 EPS of TCP to the collector. Verify: job ok; sent = counted for the TCP run; the panel reconnects; `current` = the new hash.
- [ ] **Step 7:** Set `KYR_TLS_MODE=internal` with `KYR_TLS_DOMAIN=10.1.1.181`, recreate web and api, log in over https://10.1.1.181 (expect the certificate warning), then return to `off` unless the user wants to keep it.
- [ ] **Step 8:** Record the results in the README Doğrulama table and commit.
