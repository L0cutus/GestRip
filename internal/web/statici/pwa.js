// La registrazione del worker (Pwa di root.html.heex dello standalone, che la scrive dentro la pagina): un file a sé
// dalla slice 200, perché la Content-Security-Policy (script-src 'self') non lascia eseguire script scritti nelle
// pagine. Lo collegano le pagine installabili (interne, login e reset).
if ("serviceWorker" in navigator) {
  navigator.serviceWorker.register("/sw.js", { scope: "/" });
}
