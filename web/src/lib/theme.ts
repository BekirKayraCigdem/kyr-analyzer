export type Theme = "dark" | "light";
const KEY = "kyr-theme";

export function getTheme(): Theme {
  try {
    return localStorage.getItem(KEY) === "light" ? "light" : "dark";
  } catch {
    return "dark";
  }
}

export function applyTheme(t: Theme): void {
  document.documentElement.dataset.theme = t;
}

export function setTheme(t: Theme): void {
  applyTheme(t);
  try {
    localStorage.setItem(KEY, t);
  } catch {
    /* depolama kapalı */
  }
  window.dispatchEvent(new Event("kyr-theme")); // açık ThemeToggle düğmeleri eşitlenir
}
