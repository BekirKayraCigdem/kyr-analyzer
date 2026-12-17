import { useState, type FormEvent } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useNavigate, useSearchParams } from "react-router";
import { ApiError, apiPost } from "../../api/client";
import { ShieldAlert } from "lucide-react";
import { Button } from "../../components/ui/button";
import { FormError, Field } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { LangSwitch } from "../../components/LangSwitch";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";

// Yalnız site içi yollar: adres ayrıştırılır (tarayıcı "\\" ve sekmeyi "/" sayar), origin aynı olmalı.
function safeNext(next: string | null): string {
  if (!next) return "/";
  try {
    const u = new URL(next, window.location.origin);
    if (u.origin !== window.location.origin || u.pathname.startsWith("//")) return "/";
    if (u.pathname.toLowerCase().startsWith("/login")) return "/";
    return u.pathname + u.search + u.hash;
  } catch {
    return "/";
  }
}

export function LoginPage() {
  const { t, lang } = useT();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  // İkinci adım: parola doğru ve hesapta TOTP açıksa sunucu çerez yerine kısa ömürlü bir challenge verir.
  const [challenge, setChallenge] = useState("");
  const [code, setCode] = useState("");
  const [recovery, setRecovery] = useState(false);
  const [search] = useSearchParams();
  const navigate = useNavigate();
  const qc = useQueryClient();

  function done() {
    setBusy(false);
    qc.clear(); // eski 401 sonucu "me" önbelleğinde kalmasın
    navigate(safeNext(search.get("next")), { replace: true });
  }

  function fail(err: unknown) {
    setError(err instanceof ApiError ? translateServerMessage(err.message, lang) : t("login.unreachable"));
    setBusy(false);
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    if (challenge) {
      try {
        await apiPost("/api/auth/login/totp", { challenge, code: code.trim() });
      } catch (err) {
        if (err instanceof ApiError && err.status === 401 && err.message === "login expired, sign in again") {
          // Meydan okuma bitti/tükendi: parola adımına dön.
          back();
          setError(t("login.expired"));
          setBusy(false);
          return;
        }
        fail(err);
        return;
      }
      done();
      return;
    }
    let res: { data?: { totp_required?: boolean; challenge?: string } } | undefined;
    try {
      res = await apiPost<typeof res>("/api/auth/login", { username, password });
    } catch (err) {
      fail(err);
      return;
    }
    if (res?.data?.totp_required === true && typeof res.data.challenge === "string" && res.data.challenge) {
      setChallenge(res.data.challenge);
      setPassword("");
      setBusy(false);
      return;
    }
    done();
  }

  function back() {
    setChallenge("");
    setCode("");
    setRecovery(false);
    setError("");
  }

  return (
    <main className="login grid min-h-screen bg-bg text-fg lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
      <aside
        aria-hidden="true"
        className="relative hidden flex-col justify-between overflow-hidden border-r border-border bg-surface-2 p-10 lg:flex"
        style={{
          backgroundImage:
            "linear-gradient(var(--border) 1px, transparent 1px), linear-gradient(90deg, var(--border) 1px, transparent 1px)",
          backgroundSize: "40px 40px",
        }}
      >
        <div className="flex items-center gap-2 text-lg font-semibold">
          <ShieldAlert size={24} className="text-accent" />
          kyr-analyzer
        </div>
        <div className="grid max-w-md gap-2 rounded-card border border-border bg-surface p-5">
          <p className="m-0 text-xl font-semibold tracking-tight">{t("login.tagline")}</p>
          <p className="m-0 text-sm text-muted">{t("login.taglineBody")}</p>
        </div>
      </aside>
      <div className="flex min-w-0 flex-col p-4 sm:p-6">
        <div className="login-lang flex justify-end">
          <LangSwitch />
        </div>
        <div className="grid flex-1 place-items-center">
          <form className="login-card grid w-[min(380px,100%)] gap-4 rounded-card border border-border bg-surface p-5 sm:p-7" onSubmit={submit}>
            <div className="grid gap-1">
              <h1 className="m-0 flex items-center gap-2 text-xl font-semibold tracking-tight">
                <ShieldAlert size={20} aria-hidden="true" className="text-accent lg:hidden" />
                kyr-analyzer
              </h1>
              <p className="m-0 text-sm text-muted">{t("login.subtitle")}</p>
            </div>
            {challenge ? (
              <>
                <p className="m-0 text-sm">{recovery ? t("login.recoveryPrompt") : t("login.codePrompt")}</p>
                <Field label={recovery ? t("login.recoveryCode") : t("login.code")} htmlFor="login-code">
                  <Input
                    id="login-code"
                    key={recovery ? "recovery" : "code"}
                    value={code}
                    onChange={(e) => setCode(recovery ? e.target.value : e.target.value.replace(/\D/g, "").slice(0, 6))}
                    autoComplete="one-time-code"
                    inputMode={recovery ? "text" : "numeric"}
                    maxLength={recovery ? 32 : 6}
                    autoFocus
                    required
                  />
                </Field>
                <div className="flex flex-wrap justify-between gap-2 text-sm">
                  <button
                    type="button"
                    className="h-auto border-0 bg-transparent p-0 text-accent-text shadow-none hover:underline"
                    onClick={() => {
                      setRecovery((r) => !r);
                      setCode("");
                      setError("");
                    }}
                  >
                    {recovery ? t("login.useCode") : t("login.useRecovery")}
                  </button>
                  <button type="button" className="h-auto border-0 bg-transparent p-0 text-muted shadow-none hover:underline" onClick={back}>
                    {t("login.back")}
                  </button>
                </div>
              </>
            ) : (
              <>
                <Field label={t("login.username")} htmlFor="login-user">
                  <Input id="login-user" value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" autoFocus required />
                </Field>
                <Field label={t("login.password")} htmlFor="login-pass">
                  <Input id="login-pass" type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" required />
                </Field>
              </>
            )}
            {error && <FormError>{error}</FormError>}
            <Button type="submit" disabled={busy} className="h-10">
              {challenge ? t("login.verify") : t("login.submit")}
            </Button>
          </form>
        </div>
      </div>
    </main>
  );
}
