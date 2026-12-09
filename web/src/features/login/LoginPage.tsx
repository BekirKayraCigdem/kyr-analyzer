import { useState, type FormEvent } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useNavigate, useSearchParams } from "react-router";
import { ApiError, apiPost } from "../../api/client";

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
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [search] = useSearchParams();
  const navigate = useNavigate();
  const qc = useQueryClient();

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await apiPost("/api/auth/login", { username, password });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Sunucuya ulaşılamadı");
      setBusy(false);
      return;
    }
    setBusy(false);
    qc.clear(); // eski 401 sonucu "me" önbelleğinde kalmasın
    navigate(safeNext(search.get("next")), { replace: true });
  }

  return (
    <main className="login">
      <form className="login-card" onSubmit={submit}>
        <h1>kyr-analyzer</h1>
        <label>
          Kullanıcı adı
          <input value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" autoFocus required />
        </label>
        <label>
          Parola
          <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" required />
        </label>
        {error && (
          <p role="alert" className="form-error">
            {error}
          </p>
        )}
        <button type="submit" className="primary" disabled={busy}>
          Giriş yap
        </button>
      </form>
    </main>
  );
}
