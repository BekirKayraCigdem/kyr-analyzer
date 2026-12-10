import type { ReactNode } from "react";
import { useMe } from "./useMe";

// Yalnız yönetici için içerik; izleyici (veya rol henüz bilinmiyorsa) hiçbir şey görmez.
export function AdminOnly({ children }: { children: ReactNode }) {
  const { isAdmin } = useMe();
  return isAdmin ? <>{children}</> : null;
}
