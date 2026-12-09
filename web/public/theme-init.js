// Yüklemede tema yanıp sönmesini önler; CSP için harici ve eşzamanlı yüklenir.
try {
  if (localStorage.getItem("kyr-theme") === "light") document.documentElement.dataset.theme = "light";
} catch (e) {
  /* depolama kapalı: varsayılan koyu */
}
