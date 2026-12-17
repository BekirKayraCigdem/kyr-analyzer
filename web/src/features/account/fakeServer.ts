// Sahte sunucu: sözleşmedeki istek/yanıt biçimlerini zorlar (yanlış tür -> 400), böylece
// istemci-sunucu uyuşmazlığı testlerde yakalanır. Yanıtlar {"data": ...} zarfındadır.
export type FakeSession = { id: string; created_at: string; last_seen: string; ip: string; user_agent: string; current: boolean; username?: string };
export type Call = { method: string; url: string; body?: unknown };

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status });
export const ok = (data: unknown, status = 200) => json(status, { data });
export const fail = (status: number, msg: string) => json(status, { error: msg });
const none = () => new Response(null, { status: 204 });

const RFC3339 = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$/;

export function session(over: Partial<FakeSession> = {}): FakeSession {
  return { id: "aaaaaaaaaaaaaaaa", created_at: "2026-12-17T08:00:00Z", last_seen: "2026-12-17T09:30:00Z", ip: "10.0.0.5", user_agent: "Firefox", current: false, ...over };
}

export type FakeOpts = {
  role?: "yonetici" | "izleyici";
  totp?: boolean;
  sessions?: FakeSession[];
  users?: { username: string; role: string; disabled: boolean; created_at: number; last_login: number; totp_enabled: boolean }[];
};

export function makeFake(opts: FakeOpts = {}) {
  const calls: Call[] = [];
  const st = {
    totp: opts.totp ?? false,
    role: opts.role ?? "yonetici",
    sessions: opts.sessions ?? [session({ id: "cccccccccccccccc", current: true }), session({ id: "oooooooooooooooo", ip: "10.0.0.9", user_agent: "Chrome" })],
    users: opts.users ?? [],
  };
  const isStr = (v: unknown): v is string => typeof v === "string" && v !== "";
  const handler = async (url: string, init?: RequestInit) => {
    const method = init?.method ?? "GET";
    let body: unknown;
    if (typeof init?.body === "string") body = JSON.parse(init.body);
    calls.push({ method, url, body });
    const b = (body ?? {}) as Record<string, unknown>;
    const key = `${method} ${url}`;
    switch (key) {
      case "GET /api/auth/me":
        return ok({ username: "admin", role: st.role, totp_enabled: st.totp });
      case "POST /api/auth/totp/setup":
        return ok({ secret: "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP", otpauth_url: "otpauth://totp/kyr-analyzer:admin?secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP&issuer=kyr-analyzer&algorithm=SHA1&digits=6&period=30" });
      case "POST /api/auth/totp/enable":
      case "POST /api/auth/totp/recovery":
      case "POST /api/auth/totp/disable": {
        if (!isStr(b.password) || !isStr(b.code)) return fail(400, "invalid request body");
        if (b.password !== "pw-correct-1") return fail(401, "current password is incorrect");
        if (b.code === "000000") return fail(401, "invalid code");
        if (url.endsWith("/disable")) {
          st.totp = false;
          return none();
        }
        if (url.endsWith("/enable")) st.totp = true;
        return ok({ recovery_codes: Array.from({ length: 10 }, (_, i) => `abcd${i}-efgh${i}`) });
      }
      case "GET /api/auth/sessions":
        return ok(st.sessions.map(({ username: _u, ...s }) => s));
      case "POST /api/auth/sessions/revoke-others":
        st.sessions = st.sessions.filter((s) => s.current);
        return none();
      case "GET /api/sessions":
        if (st.role !== "yonetici") return fail(403, "forbidden");
        return ok(st.sessions.map((s) => ({ ...s, username: s.username ?? "admin" })));
      default:
    }
    let m = /^DELETE \/api\/(auth\/)?sessions\/([0-9a-z]+)$/.exec(key);
    if (m) {
      if (!m[1] && st.role !== "yonetici") return fail(403, "forbidden");
      const s = st.sessions.find((x) => x.id === m![2]);
      if (!s) return fail(404, "session not found");
      st.sessions = st.sessions.filter((x) => x !== s);
      return none();
    }
    m = /^POST \/api\/users\/([^/]+)\/reset-totp$/.exec(key);
    if (m) {
      if (st.role !== "yonetici") return fail(403, "forbidden");
      st.users = st.users.map((u) => (u.username === m![1] ? { ...u, totp_enabled: false } : u));
      return none();
    }
    if (key === "GET /api/users") return ok(st.users);
    return fail(404, `unexpected ${key}`);
  };
  return { st, calls, handler };
}

// Oturum satırı biçimini doğrular (yanıt sözleşmesi): testler fake'in kendisini de denetler.
export function validSession(s: Record<string, unknown>): boolean {
  return (
    typeof s.id === "string" && typeof s.ip === "string" && typeof s.user_agent === "string" && typeof s.current === "boolean" &&
    typeof s.created_at === "string" && RFC3339.test(s.created_at) && typeof s.last_seen === "string" && RFC3339.test(s.last_seen)
  );
}
