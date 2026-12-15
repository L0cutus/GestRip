// Lo script delle tavolozze di Layouts.pwa_head/1 dello standalone, nella testa delle pagine interne: applica la
// tavolozza salvata prima che la pagina si disegni (lo si carica senza defer). La scelta resta nel browser
// (localStorage), mai sul server. Dalla slice 200 è un file a sé (la Content-Security-Policy non lascia eseguire script
// scritti nelle pagine): le tavolozze scure e la chiave arrivano dagli attributi data-scure e data-chiave del tag.
(() => {
  const script = document.currentScript;
  const DARK = (script.getAttribute("data-scure") || "").split(" ").filter(Boolean);
  const KEY = script.getAttribute("data-chiave") || "app-tema";
  const root = document.documentElement;

  // L'unico punto che applica una tavolozza: anche il selettore passa da qui. Segna anche la
  // scelta attiva, perché il riquadro resta aperto dopo una scelta.
  const apply = (id) => {
    if (id) { root.setAttribute("data-tema", id); } else { root.removeAttribute("data-tema"); }
    root.setAttribute("data-theme", DARK.indexOf(id) !== -1 ? "dark" : "light");
    document.querySelectorAll("[data-theme-choose]").forEach((button) => {
      const mine = button.getAttribute("data-theme-choose") === id;
      if (mine) { button.setAttribute("data-theme-active", ""); }
      else { button.removeAttribute("data-theme-active"); }
      button.setAttribute("aria-pressed", mine ? "true" : "false");
    });
  };

  let stored = "";
  try { stored = localStorage.getItem(KEY) || ""; } catch (e) {}
  apply(stored);

  const modal = () => document.querySelector("[data-theme-picker]");
  const current = () => root.getAttribute("data-tema") || "";
  const open = (yes) => {
    const m = modal();
    if (!m) return;
    if (yes) apply(current());
    m.hidden = !yes;
  };

  // Delegato dal documento: il selettore è disegnato dopo questo script.
  document.addEventListener("click", (event) => {
    const target = event.target;
    if (!target || !target.closest) return;
    if (target.closest("[data-theme-picker-open]")) { open(true); return; }
    if (target.closest("[data-theme-picker-close]")) { open(false); return; }
    const choice = target.closest("[data-theme-choose]");
    if (choice) {
      const id = choice.getAttribute("data-theme-choose") || "";
      apply(id);
      try { if (id) { localStorage.setItem(KEY, id); } else { localStorage.removeItem(KEY); } } catch (e) {}
      return;
    }
    const box = modal();
    if (box && !box.hidden && target === box) { open(false); }
  });

  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") { open(false); }
  });

  window.addEventListener("storage", (event) => {
    if (event.key === KEY) { apply(event.newValue || ""); }
  });
})();
