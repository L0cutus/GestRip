// Schermate del manuale d'uso (slice 049, docs/SVILUPPO.md «Schermate del manuale»). Gira nel
// container grgo-<nome>-manuale, montato al posto di banco.mjs nella stessa immagine del livello
// browser, sulla rete interna dell'istanza: fotografa SOLO il Go, con i dati sintetici, nelle due viste
// del livello browser (desktop 1440×1000, telefono 390×844). L'elenco delle schermate è
// $SCHERMATE (bench/manuale/schermate.json, letto e controllato anche da `banco manuale`); ogni voce
// ha una ricetta (sotto) che prepara la pagina in un contesto nuovo, con l'accesso del titolare
// sintetico, e un elemento da ritagliare (o la finestra intera). I PNG vanno in $USCITA; `banco` li
// copia in docs/manuale/img.
//
// Le ricette girano nell'ordine dell'elenco e alcune cambiano i dati (stampanti scelte, una busta
// nuova con le foto, un foglio di etichette mandato alla coda finta, una firma, le foto della galleria
// del capitolo 06): l'ordine dell'elenco conta. Le foto sono immagini inventate generate qui; le stampanti sono le code finte del banco
// (tools/banco/stampa.go). Le pagine si toccano in due punti soli, prima della foto: l'ora del timbro
// della firma, che cambia a ogni giro, si scrive fissa (ricetta firma-fatta); nei ritagli i pulsanti
// fissi si nascondono e la barra «← Indietro» non resta ferma in alto (ritaglio).
//
// Le ricette delle vendite (capitolo 13, slice 160, SUL_GO_CON_INDIRIZZO) girano sul Go con l'indirizzo pubblico del
// banco ($GO_TELEGRAM_URL, il Go con Telegram della slice 074b): il Go del confronto non ha indirizzo_pubblico e per la
// D-145 non emette. Il link mostrato dopo l'emissione si riscrive con indirizzo e token inventati prima della foto (un altro tocco alla pagina).
// Lì gira anche l'invito del capitolo 14 (slice 177), perché è il solo Go del banco con indirizzo_interno; il link d'invito
// si riscrive come quello della vendita. Il logo, i colori e «Termina tutte le sessioni» cambiano il Go del confronto e
// stanno in fondo all'elenco; fra barra-telefono e sessioni-terminate (l'ultima) stanno le ricette dei capitoli 01, 02,
// 07 e 08 (slice 194), che cambiano dati che le figure prima non guardano più. Lì il link del cliente si riscrive come
// gli altri, e le date del giorno del giro si spostano sul giorno fisso (fissaGiorni).
// Dalla slice 196 le figure dei capitoli 11 e 12 che i due Go del banco non sanno mostrare girano su due Go in più che
// banco manuale accende solo per questo giro (SUL_GO_BACKUP e SUL_GO_ISOLATO, tools/banco/gomanuale.go), e i due passi
// della copia remota sul Go del confronto parlano con il server SFTP finto (SFTP_FINTO).
import {constants} from 'node:fs';
import {open, readFile} from 'node:fs/promises';
import {deflateSync, crc32} from 'node:zlib';
import {chromium} from 'playwright';

// Le stesse viste del livello browser (banco.mjs).
const VISTE = {
  desktop: {viewport: {width: 1440, height: 1000}},
  telefono: {viewport: {width: 390, height: 844}, isMobile: true, hasTouch: true, deviceScaleFactor: 2},
};

const attendi = ms => new Promise(r => setTimeout(r, ms));

function origine(valore) {
  const u = new URL(valore);
  if (u.protocol !== 'https:' || u.username || u.password || u.pathname !== '/' || u.search || u.hash) {
    throw new Error('origine non valida');
  }
  return u.origin;
}

// filePrivato legge un segreto sintetico, come banco.mjs.
async function filePrivato(percorso) {
  const f = await open(percorso, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
  try {
    const st = await f.stat();
    if (!st.isFile() || (st.mode & 0o077) !== 0 || st.size < 1 || st.size > 4096) throw new Error('segreto non sicuro');
    const v = (await f.readFile('utf8')).replace(/\r?\n$/, '');
    if (!v || /[\r\n\u0000]/.test(v)) throw new Error('segreto non valido');
    return v;
  } finally {
    await f.close();
  }
}

// --- foto inventate (mai foto vere) ---------------------------------------------------------

function pezzoPNG(tipo, dati) {
  const lun = Buffer.alloc(4);
  lun.writeUInt32BE(dati.length);
  const td = Buffer.concat([Buffer.from(tipo, 'ascii'), dati]);
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(td) >>> 0);
  return Buffer.concat([lun, td, crc]);
}


// fotoOggetto è una foto inventata più tranquilla di quella del banco: uno sfondo a fasce morbide e un
// anello dorato, così le schermate restano leggere (pochi colori diversi) e somigliano a una foto di
// laboratorio. Il seme cambia sfondo e posizione.
function fotoOggetto(w, h, seme) {
  const righe = Buffer.alloc((w * 3 + 1) * h);
  const cx = w * (0.4 + (seme % 3) * 0.1), cy = h * 0.5, r1 = h * 0.22, r2 = h * 0.32;
  const fondo = [[226, 232, 240], [240, 230, 220], [222, 238, 228]][seme % 3];
  for (let y = 0; y < h; y++) {
    const o = y * (w * 3 + 1);
    const fascia = Math.floor((y / h) * 6) * 4;
    for (let x = 0; x < w; x++) {
      const d = Math.hypot(x - cx, y - cy);
      let c = fondo.map(v => v - fascia);
      if (d >= r1 && d <= r2) {
        const luce = Math.round((1 - Math.abs(d - (r1 + r2) / 2) / ((r2 - r1) / 2)) * 3) * 16;
        c = [190 + luce / 2, 150 + luce, 40 + luce / 2];
      }
      righe[o + 1 + x * 3] = c[0];
      righe[o + 2 + x * 3] = c[1];
      righe[o + 3 + x * 3] = c[2];
    }
  }
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(w, 0);
  ihdr.writeUInt32BE(h, 4);
  ihdr[8] = 8; ihdr[9] = 2;
  return Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), pezzoPNG('IHDR', ihdr),
    pezzoPNG('IDAT', deflateSync(righe)), pezzoPNG('IEND', Buffer.alloc(0))]);
}

const foto = (nome, seme) => ({name: nome, mimeType: 'image/png', buffer: fotoOggetto(640, 480, seme)});

// --- contesto -------------------------------------------------------------------------------

// senzaFotoGiaDetto (D-117, slice 133): le ricette che salvano una busta nuova senza foto non vedono la domanda «Questa
// riparazione non ha foto. Vuoi salvarla lo stesso?»: il POST /nuova porta già «Salva senza foto» (senza_foto=1), se
// il modulo non ne ha una sua. Le schermate restano quelle di prima. Dà le opzioni di route.fallback.
function senzaFotoGiaDetto(req) {
  if (req.method() !== 'POST' || new URL(req.url()).pathname !== '/nuova') return {};
  const corpo = req.postData() || '';
  if (/(^|&)(senza_foto|aggiungi_foto)=/.test(corpo)) return {};
  return {postData: corpo + (corpo ? '&' : '') + 'senza_foto=1'};
}

// contesto apre un contesto della vista con le sole richieste verso il Go (ogni altra si interrompe),
// senza la CSP delle pagine (bypassCSP, slice 201b: dalla 200 `style-src 'self'` bloccava addStyleTag),
// ed entra come titolare sintetico.
async function contesto(browser, base, vista, cred) {
  const ctx = await browser.newContext({...VISTE[vista], serviceWorkers: 'block', bypassCSP: true, locale: 'it-IT', timezoneId: 'Europe/Rome'});
  await ctx.route('**/*', route => (new URL(route.request().url()).origin === base
    ? route.fallback(senzaFotoGiaDetto(route.request())) : route.abort()));
  ctx.setDefaultTimeout(30000);
  const page = await ctx.newPage();
  // I Go delle schermate dei capitoli 11 e 12 (slice 196) partono con banco manuale: finché non rispondono, Caddy dà 502.
  for (let i = 0; ; i++) {
    const r = await page.goto(`${base}/login`);
    if (!r || r.status() < 500 || i >= 30) break;
    await attendi(1000);
  }
  await page.locator('[name="user[email]"]').fill(cred.email);
  await page.locator('[name="user[password]"]').fill(cred.password);
  await page.locator('form[action="/login"] button').click();
  await page.waitForURL(`${base}/`);
  return {ctx, page};
}

async function vai(page, base, percorso) {
  await page.goto(`${base}${percorso}`);
  await page.waitForLoadState('load');
}

// tratto disegna una firma sul riquadro: col mouse sul desktop, col dito sul telefono (eventi touch
// veri, con il dito fermo prima di alzarsi, come la ricetta firma di banco.mjs).
async function tratto(page, telefono) {
  const b = await page.locator('#signature-pad').boundingBox();
  const punti = [[0.15, 0.6], [0.25, 0.3], [0.35, 0.65], [0.45, 0.35], [0.55, 0.6], [0.65, 0.4], [0.8, 0.55]]
    .map(([x, y]) => [b.x + b.width * x, b.y + b.height * y]);
  if (telefono) {
    const cdp = await page.context().newCDPSession(page);
    const [x0, y0] = punti[0];
    await cdp.send('Input.dispatchTouchEvent', {type: 'touchStart', touchPoints: [{x: x0, y: y0}]});
    for (const [x, y] of punti.slice(1)) {
      await cdp.send('Input.dispatchTouchEvent', {type: 'touchMove', touchPoints: [{x, y}]});
      await attendi(30);
    }
    const [xf, yf] = punti[punti.length - 1];
    for (let i = 0; i < 5; i++) {
      await attendi(50);
      await cdp.send('Input.dispatchTouchEvent', {type: 'touchMove', touchPoints: [{x: xf, y: yf}]});
    }
    await cdp.send('Input.dispatchTouchEvent', {type: 'touchEnd', touchPoints: []});
    await attendi(300);
  } else {
    await page.mouse.move(...punti[0]);
    await page.mouse.down();
    for (const [x, y] of punti.slice(1)) await page.mouse.move(x, y, {steps: 4});
    await page.mouse.up();
  }
}

// Una busta nuova con due foto, come la fa il personale in «Nuova riparazione»: dati inventati.
// etichettaManuale è il numero dell'etichetta della prossima busta della ricetta: ogni busta ne ha una
// sua, perché dalla slice 053 una seconda busta aperta con la stessa etichetta riceve l'avviso delle
// gemelle invece di salvarsi (slice 055d).
let etichettaManuale = 900;

async function nuovaBustaConFoto(page, base) {
  await vai(page, base, '/nuova');
  await page.locator('#intake-photos').waitFor({state: 'visible'});
  await page.locator('[name="repair[customer_name]"]').fill('Cliente del manuale');
  await page.locator('[name="repair[description]"]').fill('Anello da ridimensionare');
  await page.locator('[name="repair[qr_code]"]').fill(`RIP-2026-${String(etichettaManuale++).padStart(4, '0')}`);
  await page.locator('#intake-gallery-input').setInputFiles([foto('anello-1.png', 3), foto('anello-2.png', 5)]);
  await page.locator('#intake-photo-status', {hasText: '2 foto pronte per la busta.'}).waitFor();
  await page.locator('#new-repair-form button[type=submit]').click();
  await page.locator('.flash-info', {hasText: 'salvata'}).first().waitFor();
}

// ritaglio è il riquadro che contiene tutti gli elementi del selettore (per esempio «.flash-info,
// main»: il messaggio sta fuori da main), sulla pagina intera, con 12 px intorno e tutta la larghezza
// dei contenuti che escono di lato (una riga più larga del suo riquadro resta intera). Prima i pulsanti
// fissi («🏠 Lista») si nascondono e la barra «← Indietro» smette di stare ferma in alto: in un ritaglio
// coprirebbero l'elemento (è uno dei due tocchi alla pagina, vedi in cima).
async function ritaglio(page, sel) {
  await page.addStyleTag({content: '.gs-fab, .gs-fab-spacer { display: none !important; } .gs-back-bar { position: static !important; }'});
  await page.evaluate(() => window.scrollTo(0, 0));
  await page.locator(sel).first().waitFor();
  return page.evaluate(s => {
    let sx = Infinity, su = Infinity, dx = -Infinity, giu = -Infinity;
    for (const el of document.querySelectorAll(s)) {
      const r = el.getBoundingClientRect();
      if (r.width === 0 && r.height === 0) continue;
      sx = Math.min(sx, r.left); su = Math.min(su, r.top); giu = Math.max(giu, r.bottom);
      dx = Math.max(dx, r.right);
      for (const d of el.querySelectorAll('*')) dx = Math.max(dx, d.getBoundingClientRect().right);
    }
    const larga = document.documentElement.scrollWidth;
    const x = Math.max(0, sx - 12), y = Math.max(0, su + window.scrollY - 12);
    return {x, y, width: Math.min(larga, dx + 12) - x, height: giu - su + 24};
  }, sel);
}

// immaginiCaricate aspetta (al più 30 s) che le immagini del selettore siano caricate e disegnabili.
async function immaginiCaricate(page, sel) {
  await page.waitForFunction(s => [...document.querySelectorAll(s)].every(i => i.complete && i.naturalWidth > 0), sel);
}

// --- capitolo 09, le oreficerie e i lotti (slice 099) ---------------------------------------
// Tutto con dati inventati: un'oreficeria «Oreficeria del manuale» e tre buste sue, pronte, create da
// «Nuova riparazione» come le fa il personale. Un lotto solo, preparato dalla prima ricetta che lo
// vuole (preparaLotto) e riusato dalle altre: due buste dentro e una ancora fra le «Pronte di … non
// ancora in lotto». Il lotto resta aperto: la pagina pubblica e lo storico si fotografano sul lotto 1
// dei dati sintetici, già inviato (token SINTETICO-banco-lotto-14-xxxxxxx). Le date si scrivono fisse (fissaOra).
const OREFICERIA_MANUALE = 'Oreficeria del manuale';
const GIORNO_FISSO = '15/03/2026';
const ORA_FISSA = '10:30';
let lottoManuale = null;

// assicuraOreficeria aggiunge da «Anagrafiche» l'oreficeria del manuale, se non c'è già. Se la aggiunge, la
// pagina resta con il messaggio «Oreficeria "…" aggiunta.».
async function assicuraOreficeria(page, base) {
  await vai(page, base, '/settings/anagrafiche');
  const esiste = await page.locator('#oreficerie-list input[name="oreficeria[name]"]')
    .evaluateAll((campi, nome) => campi.some(i => i.value === nome), OREFICERIA_MANUALE);
  if (esiste) return;
  await page.locator('#new-oreficeria-name').fill(OREFICERIA_MANUALE);
  await page.locator('#new-oreficeria-phone').fill('+39 000 000 0001');
  await page.locator('#new-oreficeria-form button[type=submit]').click();
  await page.locator('.flash-info', {hasText: 'aggiunta.'}).first().waitFor();
}

// fissaOra scrive fisse le date (gg/mm/aaaa, con l'ora se c'è) nei testi degli elementi del selettore: il lotto
// aperto dalla ricetta e quelli dei dati sintetici portano la data del giorno del giro, che cambierebbe a ogni
// giro (come l'ora della firma, ricetta firma-fatta). Tutte le date diventano le stesse, così le figure sono
// coerenti fra loro.
async function fissaOra(page, sel) {
  await page.evaluate(([s, giorno, ora]) => {
    for (const el of document.querySelectorAll(s)) {
      const w = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
      for (let n = w.nextNode(); n; n = w.nextNode()) {
        n.textContent = n.textContent.replace(/\d{2}\/\d{2}\/\d{4}( \d{2}:\d{2})?/g, (_, o) => giorno + (o ? ' ' + ora : ''));
      }
    }
  }, [sel, GIORNO_FISSO, ORA_FISSA]);
}

// preparaLotto crea tre buste pronte dell'oreficeria del manuale, apre il suo lotto e ci mette due buste
// (la prima scrivendo il numero, la seconda con «Aggiungi» dell'elenco). Dà il percorso del lotto e l'id di una
// busta che c'è dentro. Una volta sola per giro.
async function preparaLotto(page, base) {
  if (lottoManuale) return lottoManuale;
  await assicuraOreficeria(page, base);
  const numeri = [];
  for (const descrizione of ['Anello da ridimensionare', 'Collana da riparare', 'Orecchini senza chiusura']) {
    const n = etichettaManuale++;
    numeri.push(String(n).padStart(4, '0'));
    const codice = `RIP-2026-${numeri[numeri.length - 1]}`;
    await vai(page, base, '/nuova');
    await page.locator('[name="repair[customer_name]"]').fill('Cliente del manuale');
    await page.locator('[name="repair[description]"]').fill(descrizione);
    await page.locator('[name="repair[qr_code]"]').fill(codice);
    await page.locator('[name="repair[oreficeria_id]"]').selectOption({label: OREFICERIA_MANUALE});
    await page.locator('#new-repair-form button[type=submit]').click();
    await page.locator('.flash-info', {hasText: 'salvata'}).first().waitFor();
    // La scheda dal codice dell'etichetta (il riquadro della lista), poi «Pronta».
    await vai(page, base, '/');
    await page.locator('#repair-search-code').fill(codice);
    await page.locator('#repair-search-code').press('Enter');
    await page.locator('#qr-action').waitFor({state: 'visible'});
    await Promise.all([page.waitForURL(/\/repairs\/\d+$/), page.locator('#qr-btn-consulta').click()]);
    await page.waitForLoadState('load');
    await page.locator('#transition_status').selectOption('pronta');
    await page.locator('#repair-status-form button').click();
    await page.locator('#repair-notice').waitFor();
  }
  await vai(page, base, '/ready-lots');
  await page.locator('#ready-lot-goldsmith').selectOption({label: OREFICERIA_MANUALE});
  await Promise.all([page.waitForURL(/\/ready-lots\/\d+$/), page.locator('#ready-lot-open-form button[type=submit]').click()]);
  await page.waitForLoadState('load');
  const percorso = new URL(page.url()).pathname;
  const contaBuste = n => page.waitForFunction(x => (document.getElementById('ready-lot-bag-count') || {}).textContent === x, String(n));
  await page.locator('#ready-lot-bag-number').fill(`${numeri[0]}/26`);
  await page.locator('#ready-lot-add-form button[type=submit]').click();
  await contaBuste(1);
  await page.locator('#ready-lot-candidates button').first().click();
  await contaBuste(2);
  const id = await page.locator('#ready-lot-bags li').first().getAttribute('id');
  lottoManuale = {percorso, busta: Number(id.replace('ready-lot-bag-', ''))};
  return lottoManuale;
}

// --- capitolo 10, il dettato AI e la stima dei tempi (slice 118) ------------------------------
// Dati inventati. La stima vuole almeno 20 buste pronte in bottega negli ultimi 365 giorni: i dati sintetici non le
// hanno (le loro buste sono accettate a marzo, oltre i 90 giorni), quindi preparaStima ne crea 22 da «Nuova
// riparazione» con la data di ricezione qualche giorno prima del giro e le porta a «Pronta» il giorno del giro. Il
// dettato usa il modello finto del banco (modello.invalid, nella rete dell'istanza: lo raggiunge il Go, e lo script lo
// programma da Node come banco.mjs; il browser parla solo con il Go). La raccolta dei dettati è già accesa dal banco
// con una busta nel lotto (tools/banco/raccolta.go). L'ordine delle voci: prima «🔒 Dettato AI» (assistente non
// configurato), poi le ricette che lo configurano sul modello finto, per ultima quella che lo punta su 127.0.0.1 con una
// chiave (la figura della pagina «Assistente e dettatura»).
const MODELLO_FINTO = 'http://modello.invalid:8082';
let stimaManuale = null;
let assistenteManuale = false;

async function modelloFinto(percorso, risposte) {
  const r = await fetch(MODELLO_FINTO + percorso, {method: 'POST', headers: {'content-type': 'application/json'},
    body: JSON.stringify(risposte)});
  if (!r.ok) throw new Error(`modello finto: ${r.status}`);
}

// giornoRoma è la data (aaaa-mm-gg) di giorni fa, nel fuso del negozio.
const giornoRoma = giorni => new Intl.DateTimeFormat('sv-SE', {timeZone: 'Europe/Rome'}).format(new Date(Date.now() - giorni * 86400000));

// compilaNuova apre «Nuova riparazione» con il modulo aperto e scrive i campi che la voce ha (dati inventati), senza
// premere «Genera busta». Senza codice il campo dell'etichetta resta vuoto.
async function compilaNuova(page, base, v) {
  await vai(page, base, '/nuova');
  await page.locator('#manual-intake').evaluate(d => { d.open = true; });
  await page.locator('[name="repair[customer_name]"]').fill(v.cliente);
  await page.locator('[name="repair[description]"]').fill(v.descrizione);
  for (const [campo, sel] of [['telefono', '#customer-phone'], ['ricevuta', '#repair_accepted_on'],
    ['consegna', '#repair_expected_on'], ['note', '#repair_public_notes'], ['noteInterne', '#repair_internal_notes'],
    ['preventivo', '#repair_estimate_euros'], ['codice', '[name="repair[qr_code]"]']]) {
    if (v[campo]) await page.locator(sel).fill(v[campo]);
  }
}

// apriDaCodice apre la scheda dal codice dell'etichetta (il riquadro della lista, «👁 Consultazione») e ne dà l'id.
async function apriDaCodice(page, base, codice) {
  await vai(page, base, '/');
  await page.locator('#repair-search-code').fill(codice);
  await page.locator('#repair-search-code').press('Enter');
  await page.locator('#qr-action').waitFor({state: 'visible'});
  await Promise.all([page.waitForURL(/\/repairs\/\d+$/), page.locator('#qr-btn-consulta').click()]);
  await page.waitForLoadState('load');
  return Number(new URL(page.url()).pathname.split('/').pop());
}

// bustaNuova salva una busta da «Nuova riparazione» (dati inventati, un'etichetta sua se la voce non ne dà una) e dà l'id
// della scheda.
async function bustaNuova(page, base, v) {
  const codice = v.codice || `RIP-2026-${String(etichettaManuale++).padStart(4, '0')}`;
  await compilaNuova(page, base, {...v, codice});
  await page.locator('#new-repair-form button[type=submit]').click();
  await page.locator('.flash-info', {hasText: 'salvata'}).first().waitFor();
  return apriDaCodice(page, base, codice);
}

// preparaCestino crea una busta del manuale e la butta nel cestino dalla scheda («🗑 Sposta nel cestino», la domanda si
// accetta), e ne dà l'id. Una volta per giro: la pagina «🗑 Cestino» e il registro attività del capitolo 12 la leggono.
let cestinoManuale = null;
async function preparaCestino(page, base) {
  if (cestinoManuale) return cestinoManuale;
  const id = await bustaNuova(page, base, {cliente: 'Cliente del manuale', descrizione: 'Collana da accorciare di due centimetri'});
  page.once('dialog', d => d.accept());
  await Promise.all([page.waitForURL(u => !u.pathname.startsWith('/repairs/')), page.locator('#trash-repair').click()]);
  await page.locator('.flash-info', {hasText: 'Busta spostata nel cestino.'}).waitFor();
  cestinoManuale = id;
  return id;
}

// preparaStima crea le 22 buste pronte (da 4 a 14 giorni dalla ricezione, tutte in bottega) e una busta in lavorazione
// con «Giorni in più» 4, di cui dà l'id. La stima resta spenta (come dopo un import), il supplemento 7-8. Una volta per giro.
async function preparaStima(page, base) {
  if (stimaManuale) return stimaManuale;
  const durate = [4, 5, 5, 6, 6, 6, 7, 7, 7, 7, 7, 8, 8, 8, 8, 9, 9, 10, 10, 11, 12, 14];
  const lavori = ['Anello da lucidare', 'Catenina da saldare', 'Orecchini da ripulire', 'Fede da allargare'];
  for (const [i, giorni] of durate.entries()) {
    await bustaNuova(page, base, {cliente: 'Cliente del manuale', descrizione: lavori[i % lavori.length], ricevuta: giornoRoma(giorni)});
    await page.locator('#transition_status').selectOption('pronta');
    await page.locator('#repair-status-form button').click();
    await page.locator('#repair-notice').waitFor();
  }
  const id = await bustaNuova(page, base, {cliente: 'Cliente del manuale', descrizione: 'Bracciale con maglia rotta da sostituire'});
  await vai(page, base, `/repairs/${id}?modifica=1`);
  await page.locator('#repair_extra_days').fill('4');
  await Promise.all([page.waitForURL(u => !u.searchParams.has('modifica')), page.locator('#save-repair').click()]);
  await page.waitForLoadState('load');
  stimaManuale = id;
  return id;
}

// configuraAssistente punta estrazione e trascrizione sul modello finto, senza chiave (una chiave in chiaro verso un altro
// host si rifiuta). Una volta per giro.
async function configuraAssistente(page, base) {
  if (assistenteManuale) return;
  await vai(page, base, '/settings/assistente');
  await page.locator('#ai_endpoint').fill(MODELLO_FINTO);
  await page.locator('#ai_model').fill('modello-finto');
  await page.locator('#ai-form button[type=submit]').click();
  await page.locator('.flash-info', {hasText: 'Impostazione salvata.'}).waitFor();
  await page.locator('#stt_endpoint').fill(MODELLO_FINTO);
  await page.locator('#stt-form button[type=submit]').click();
  await page.locator('.flash-info', {hasText: 'Impostazione salvata.'}).waitFor();
  assistenteManuale = true;
}

// estrai scrive il dettato, preme «✦ Estrai con AI» e aspetta l'esito riuscito.
async function estrai(page, dettato) {
  await page.locator('#assist-text').fill(dettato);
  await page.locator('#assist-estrai').click();
  await page.locator('#assist-status', {hasText: 'Dati estratti'}).waitFor();
}

// bustaDalDettato salva una busta dopo l'estrazione (la risposta predefinita del modello finto): la raccolta, se accesa, la
// prende.
async function bustaDalDettato(page, base) {
  await vai(page, base, '/nuova');
  await estrai(page, 'Mario Esempio, anello da lucidare, preventivo 30 euro');
  await page.locator('[name="repair[qr_code]"]').fill(`RIP-2026-${String(etichettaManuale++).padStart(4, '0')}`);
  await page.locator('#new-repair-form button[type=submit]').click();
  await page.locator('.flash-info', {hasText: 'salvata'}).first().waitFor();
}

// wavProva è un WAV inventato (1 s di un tono a 440 Hz, 16 kHz, mono): il trascrittore finto risponde con il testo
// programmato, la clip non si ascolta.
function wavProva() {
  const n = 16000, dati = Buffer.alloc(n * 2);
  for (let i = 0; i < n; i++) dati.writeInt16LE(Math.round(Math.sin(2 * Math.PI * 440 * i / 16000) * 8000), i * 2);
  const t = Buffer.alloc(44);
  t.write('RIFF', 0); t.writeUInt32LE(36 + dati.length, 4); t.write('WAVE', 8); t.write('fmt ', 12);
  t.writeUInt32LE(16, 16); t.writeUInt16LE(1, 20); t.writeUInt16LE(1, 22); t.writeUInt32LE(16000, 24);
  t.writeUInt32LE(32000, 28); t.writeUInt16LE(2, 32); t.writeUInt16LE(16, 34); t.write('data', 36); t.writeUInt32LE(dati.length, 40);
  return Buffer.concat([t, dati]);
}

// --- capitolo 13, le vendite con garanzia (slice 160) -----------------------------------------
// Tutto con dati inventati, sul Go con l'indirizzo pubblico. Una vendita sola del manuale, preparata dalla prima ricetta
// che la vuole e portata avanti dalle altre (bozza con due foto, emessa da vendita-emessa, chiusa con «Reso», nel cestino):
// le date si scrivono fisse nel modulo, quindi il numero del documento è V-2026-… e le figure non cambiano da un giro
// all'altro (resta legato ai dati sintetici solo il numero: la vendita sintetica è V-2026-0001).
const VENDITA_MANUALE = {data: '2026-03-15', canale: 'Etsy', articolo: 'Anello in oro giallo con zaffiro', matricola: 'MAN-0001',
  prezzo: '150,50', acquirente: 'Acquirente del manuale', indirizzo: 'Via del Manuale 1', cap: '00000', citta: 'Paese inventato',
  email: 'acquirente@esempio.test'};
const SECONDA_BOZZA = {data: '2026-03-20', canale: 'Vinted', articolo: 'Collana in argento con ciondolo',
  acquirente: 'Seconda acquirente del manuale'};
const GIORNO_CHIUSURA = '2026-04-02';
// LINK_MANUALE è il link mostrato una volta nella figura: indirizzo e token inventati (43 caratteri, come un token vero).
const LINK_MANUALE = 'https://negozio.esempio.test/w/TokenInventatoDelManualeNonVero-00000000000';
let venditaManuale = null;
let venditaEmessa = false;
let venditaChiusa = false;
let secondaBozza = false;
let venditaNelCestino = false;
// tokenManuale è il token vero della vendita del manuale, letto prima di riscrivere il link: resta qui, mai in una foto o
// in un messaggio. Serve a garanzia-rifiuto (la vendita è nel cestino).
let tokenManuale = null;

// compilaVendita scrive i campi del modulo della vendita (#sale-form) che la voce ha; la garanzia resta quella già
// scritta (24 mesi).
async function compilaVendita(page, v) {
  await page.locator('#sale_sale_on').fill(v.data);
  await page.locator('#sale_channel').selectOption(v.canale);
  await page.locator('#sale_item_description').fill(v.articolo);
  await page.locator('#sale_buyer_display_name').fill(v.acquirente);
  for (const [campo, sel] of [['matricola', '#sale_serial_number'], ['prezzo', '#sale_price_euros'],
    ['indirizzo', '#sale_buyer_address'], ['cap', '#sale_buyer_postal_code'], ['citta', '#sale_buyer_city'],
    ['email', '#sale_buyer_email']]) {
    if (v[campo]) await page.locator(sel).fill(v[campo]);
  }
}

// preparaBozzaVendita salva la bozza della vendita del manuale e le carica due foto, una per volta come dal modulo; dà
// l'id. Una volta per giro.
async function preparaBozzaVendita(page, base) {
  if (venditaManuale) return venditaManuale;
  await vai(page, base, '/sales/nuova');
  await compilaVendita(page, VENDITA_MANUALE);
  await Promise.all([page.waitForURL(u => /^\/sales\/\d+$/.test(u.pathname)), page.locator('#sale-form button[type=submit]').click()]);
  await page.locator('#flash-info, .flash-info', {hasText: 'Vendita salvata.'}).first().waitFor();
  const id = Number(new URL(page.url()).pathname.split('/').pop());
  for (const [nome, seme] of [['anello-fronte.png', 1], ['anello-lato.png', 8]]) {
    await vai(page, base, `/sales/${id}`);
    await page.locator('#photo-form input[type=file]').setInputFiles([foto(nome, seme)]);
    await page.locator('#photo-form button[type=submit]').click();
    await page.locator('#flash-info, .flash-info', {hasText: 'Foto salvata.'}).first().waitFor();
  }
  venditaManuale = id;
  return id;
}

// preparaVenditaEmessa dà l'id della vendita del manuale già emessa da vendita-emessa (che deve girare prima).
async function preparaVenditaEmessa() {
  if (!venditaManuale || !venditaEmessa) throw new Error('la vendita del manuale non è ancora emessa (ricetta vendita-emessa)');
  return venditaManuale;
}

// preparaVenditaChiusa chiude la vendita del manuale con «Reso», la data e il motivo (la domanda si accetta). Una volta.
async function preparaVenditaChiusa(page, base) {
  const id = await preparaVenditaEmessa();
  if (venditaChiusa) return id;
  await vai(page, base, `/sales/${id}`);
  await page.locator('#closure_operation').selectOption('return');
  await page.locator('#closure_closed_on').fill(GIORNO_CHIUSURA);
  await page.locator('#closure_reason').fill("L'acquirente ha restituito l'anello: la misura non andava bene.");
  page.once('dialog', d => d.accept());
  await page.locator('#close-form button[type=submit]').click();
  await page.locator('#flash-info, .flash-info', {hasText: 'Vendita salvata.'}).first().waitFor();
  venditaChiusa = true;
  return id;
}

// --- capitolo 13, cosa vede l'acquirente (slice 168) --------------------------------------------
// La pagina pubblica della garanzia /w/<token> (sul Go con l'indirizzo pubblico, che la serve sulla sua origine come nello
// scenario garanzia-pubblica di banco.mjs). Una vendita sua, la «vendita della garanzia», con due foto, emessa e corretta
// una volta (Revisione 1 sostituita, Revisione 2 la più recente), chiusa con «Reso» da garanzia-chiusa; una seconda
// vendita del 10/01/2025 con 12 mesi per la striscia gialla (garanzia finita il 10/01/2026; il link vale fino al
// 10/01/2028, poi la pagina è il rifiuto e la data va spostata). La striscia verde vale fino al 15/03/2028. I token si
// leggono dal link mostrato una volta e restano qui: non vanno mai in una foto né in un messaggio d'errore. Le ricette
// girano dopo vendite-cestino: il registro e il cestino delle figure 13.1 e 13.10 non vedono queste vendite.
const VENDITA_GARANZIA = {data: '2026-03-15', canale: 'eBay', articolo: 'Bracciale in oro bianco a maglia veneziana',
  matricola: 'MAN-0002', prezzo: '220', acquirente: 'Terzo acquirente del manuale'};
const ARTICOLO_CORRETTO = 'Bracciale in oro bianco a maglia veneziana, 19 cm';
const VENDITA_SCADUTA = {data: '2025-01-10', canale: 'Subito', articolo: 'Orecchini in argento con perla',
  acquirente: 'Quarto acquirente del manuale', mesi: '12'};
let garanzia = null; // {id, vecchio, nuovo}: i token della Revisione 1 e della 2
let garanziaChiusa = false;
// La revoca della Revisione 1 della vendita della garanzia (slice 197), una volta per giro.
const MOTIVO_REVOCA = 'Il foglio con il QR è finito nel pacco sbagliato: stampato di nuovo con la Revisione 2.';
let revocaFatta = false;
// QR_VECCHIO_SINTETICO è il percorso di un QR del vecchio programma delle garanzie sulla vendita sintetica del banco
// (idFlaskBanco 4711, firma del segreto Flask sintetico, scadenza nel 2100): lo stesso dello scenario garanzia-flask.
const QR_VECCHIO_SINTETICO = '/g/4711?t=22a134877d4da2e12a19f63727b81fab&exp=4102444800';
let tokenScaduta = null;

// tokenDelLink dà il token (l'ultimo pezzo dopo /w/) di un link mostrato una volta.
function tokenDelLink(link) {
  const m = String(link || '').match(/\/w\/([A-Za-z0-9_-]{43})$/);
  if (!m) throw new Error('link mostrato di forma diversa');
  return m[1];
}

// emettiEToken salva la bozza della vendita v (con le foto date), la emette (la domanda si accetta) e dà id e token.
async function emettiEToken(page, base, v, fotoBozza) {
  await vai(page, base, '/sales/nuova');
  await compilaVendita(page, v);
  if (v.mesi) await page.locator('#sale_warranty_months').fill(v.mesi);
  await Promise.all([page.waitForURL(u => /^\/sales\/\d+$/.test(u.pathname)), page.locator('#sale-form button[type=submit]').click()]);
  await page.locator('#flash-info, .flash-info', {hasText: 'Vendita salvata.'}).first().waitFor();
  const id = Number(new URL(page.url()).pathname.split('/').pop());
  for (const [nome, seme] of fotoBozza) {
    await vai(page, base, `/sales/${id}`);
    await page.locator('#photo-form input[type=file]').setInputFiles([foto(nome, seme)]);
    await page.locator('#photo-form button[type=submit]').click();
    await page.locator('#flash-info, .flash-info', {hasText: 'Foto salvata.'}).first().waitFor();
  }
  await vai(page, base, `/sales/${id}`);
  page.once('dialog', d => d.accept());
  await page.locator('#issue-sale').click();
  await page.locator('#issued-public-link a').waitFor();
  return {id, token: tokenDelLink(await page.locator('#issued-public-link a').getAttribute('href'))};
}

// preparaGaranzia emette la vendita della garanzia e la corregge una volta (la descrizione cambia): dà id e i due token.
async function preparaGaranzia(page, base) {
  if (garanzia) return garanzia;
  const {id, token} = await emettiEToken(page, base, VENDITA_GARANZIA, [['bracciale-fronte.png', 3], ['bracciale-chiusura.png', 5]]);
  await vai(page, base, `/sales/${id}`);
  await page.locator('#sale_item_description').fill(ARTICOLO_CORRETTO);
  page.once('dialog', d => d.accept());
  await page.locator('#sale-form button', {hasText: 'Emetti correzione'}).click();
  await page.locator('#issued-public-link a').waitFor();
  garanzia = {id, vecchio: token, nuovo: tokenDelLink(await page.locator('#issued-public-link a').getAttribute('href'))};
  return garanzia;
}

// paginaGaranzia apre la pagina pubblica del token (o il percorso dato) e aspetta le foto (caricate subito: sulla pagina
// sono «lazy»).
async function paginaGaranzia(page, base, token, percorso) {
  await vai(page, base, percorso || `/w/${token}`);
  await page.locator('#public-warranty').waitFor();
  await page.evaluate(() => document.querySelectorAll('#public-photos img').forEach(i => { i.loading = 'eager'; }));
  await immaginiCaricate(page, '#public-photos img');
}

// --- capitolo 14, l'amministrazione (slice 177) ---------------------------------------------
// L'invito gira sul Go con l'indirizzo pubblico (SUL_GO_CON_INDIRIZZO): è l'unico del banco con indirizzo_interno, senza il
// quale il Go non crea il link (D-32). Il link «mostrato una volta» si riscrive con un indirizzo e un token inventati
// prima della foto, come quello della vendita; il token vero resta qui (tokenInvito) per la pagina «Scegli la tua
// password». L'email del titolare sintetico ha il nome dell'istanza dentro: si riscrive fissa. Le ricette che cambiano i
// dati (il logo, i colori, «Termina tutte le sessioni») stanno in fondo all'elenco e girano sul Go del confronto: dopo
// di loro ci sono solo le figure dei capitoli 01, 02, 07 e 08 (slice 194), tutte ritagliate senza la barra, e per
// ultima sessioni-terminate.
const EMAIL_INVITO = 'giulia.esempio@example.com';
const LINK_INVITO = 'https://negozio.esempio.test/invito/LinkInventatoDelManualeNonVero-0000000000000';
const EMAIL_TITOLARE = 'titolare@example.com';
let tokenInvito = null;
let logoCaricato = false;
let coloriSalvati = false;

// fissaEmailTitolare scrive fissa l'email del titolare sintetico («titolare<istanza>@example.invalid») nei testi del selettore.
async function fissaEmailTitolare(page, sel) {
  await page.evaluate(([s, fissa]) => {
    for (const el of document.querySelectorAll(s)) {
      const w = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
      for (let n = w.nextNode(); n; n = w.nextNode()) {
        n.textContent = n.textContent.replace(/titolare[A-Za-z0-9._-]*@example\.invalid/g, fissa);
      }
    }
  }, [sel, EMAIL_TITOLARE]);
}

// fuori toglie l'accesso del contesto (i cookie), per le pagine che si vedono prima del login.
async function fuori(page) {
  await page.context().clearCookies();
}

// --- capitoli 01, 02, 07 e 08: la busta, la scheda, i messaggi e gli artigiani (slice 194) ----------------
// Tutto con dati inventati. La «busta del manuale» (BUSTA_MANUALE, Anna Esempio, etichetta 0145/26) si compila in
// «Nuova riparazione» per le figure del capitolo 01 (i tre avvisi di «Genera busta» non salvano niente), si salva sul Go
// del confronto per la scheda del capitolo 02 (poi messa in attesa) e sul Go con l'indirizzo pubblico per il link del
// cliente (01) e i messaggi (07: portata in «Preventivo», avviso WhatsApp, pagina del cliente). Il link «mostrato una
// volta» si riscrive con un indirizzo e un token inventati (LINK_CLIENTE) prima della foto; il token vero resta qui
// (tokenCliente) per aprire la pagina del cliente. Il capitolo 08 usa gli artigiani dei dati sintetici («Laboratorio
// Sintetico» con la 4/26 fuori bottega dal 06/01/2026, «Incastonatore Sintetico») e apre una consegna nuova con due
// buste del manuale. Le date del giorno del giro (e quelle vicine) si spostano sul giorno fisso con fissaGiorni.
// Queste ricette stanno in fondo all'elenco, dopo barra-telefono (aprire la 9/26 o la 23/26 segna lette le loro notifiche
// e cambierebbe la campanella della figura 14.12) e prima di sessioni-terminate, l'ultima.
const GIORNO_FISSO_ISO = GIORNO_FISSO.split('/').reverse().join('-');
const BUSTA_MANUALE = {cliente: 'Anna Esempio', telefono: '333 000 0003',
  descrizione: 'Anello in oro giallo con zaffiro: ridimensionare alla misura 14 e lucidare',
  note: 'Lucidatura compresa nel prezzo.', noteInterne: 'Zaffiro con una piccola scheggiatura sul bordo, già fatta vedere alla cliente.',
  preventivo: '45', codice: 'RIP-2026-0145'};
// LINK_CLIENTE è il link del cliente mostrato una volta nella figura 1.5: indirizzo e token inventati.
const LINK_CLIENTE = 'https://negozio.esempio.test/r/LinkInventatoDelManualeNonVero-0000000000';
// LINK_ARTIGIANO_SINTETICO è il vecchio link firmato della pagina dell'artigiano della 4/26 dei dati sintetici (lo stesso
// dello scenario pagina-artigiano, segreto Flask del banco, scadenza nel 2100): niente di vero.
const LINK_ARTIGIANO_SINTETICO = '/artigiano/4/26?t=4102444800.94c6242484cf3e7d';
let tokenCliente = null;
let preventivoCliente = false;
let bustaScheda = null;
let attesaScheda = false;
let consegnaManuale = null;

// scartoGiorni è quanti giorni il giorno del giro viene dopo il giorno fisso (negativo se prima).
const scartoGiorni = () => Math.round((Date.parse(giornoRoma(0)) - Date.parse(GIORNO_FISSO_ISO)) / 86400000);

// fissaGiorni sposta sul giorno fisso le date vicine al giorno del giro (al più 60 giorni prima o dopo), nei testi e nei
// campi data degli elementi del selettore: la data di oggi diventa GIORNO_FISSO, le altre tengono la loro distanza (una
// consegna fra dieci giorni resta dieci giorni dopo), l'ora attaccata a una data spostata diventa ORA_FISSA. Le date
// lontane, come quelle fisse dei dati sintetici (06/01/2026), restano come sono. Riconosce gg/mm/aaaa (con « hh:mm» o
// « hh:mm:ss») e aaaa-mm-gg.
async function fissaGiorni(page, sel) {
  await page.evaluate(([s, scarto, ora]) => {
    const giorno = 86400000;
    const due = n => String(n).padStart(2, '0');
    const sposta = (a, m, g) => {
      const t = Date.UTC(a, m - 1, g);
      const oggi = Date.now() - (Date.now() % giorno); // basta il giorno: il confronto è a ±60
      if (Math.abs(t - oggi) > 61 * giorno) return null;
      const d = new Date(t - scarto * giorno);
      return [d.getUTCFullYear(), d.getUTCMonth() + 1, d.getUTCDate()];
    };
    const testo = v => v
      .replace(/\b(\d{2})\/(\d{2})\/(\d{4})( \d{2}:\d{2}(:\d{2})?)?/g, (tutto, g, m, a, o, sec) => {
        const n = sposta(+a, +m, +g);
        return n ? `${due(n[2])}/${due(n[1])}/${n[0]}${o ? ' ' + ora + (sec ? ':00' : '') : ''}` : tutto;
      })
      .replace(/\b(\d{4})-(\d{2})-(\d{2})\b/g, (tutto, a, m, g) => {
        const n = sposta(+a, +m, +g);
        return n ? `${n[0]}-${due(n[1])}-${due(n[2])}` : tutto;
      });
    for (const el of document.querySelectorAll(s)) {
      const w = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
      for (let n = w.nextNode(); n; n = w.nextNode()) {
        const t = testo(n.textContent);
        if (t !== n.textContent) n.textContent = t;
      }
      for (const i of el.querySelectorAll('input[type=date]')) if (i.value) i.value = testo(i.value);
    }
  }, [sel, scartoGiorni(), ORA_FISSA]);
}

// preparaBustaScheda salva la busta del manuale sul Go del confronto (consegna fra dieci giorni) e ne dà l'id. Una volta.
async function preparaBustaScheda(page, base) {
  if (bustaScheda) return bustaScheda;
  bustaScheda = await bustaNuova(page, base, {...BUSTA_MANUALE, consegna: giornoRoma(-10)});
  return bustaScheda;
}

// preparaPreventivoCliente porta in «Preventivo» la busta del manuale del Go con l'indirizzo pubblico (salvata da
// nuova-salvata, che deve girare prima) e ne dà l'id. Una volta.
async function preparaPreventivoCliente(page, base) {
  if (!tokenCliente) throw new Error('manca la busta del manuale con il link (ricetta nuova-salvata)');
  const id = await apriDaCodice(page, base, BUSTA_MANUALE.codice);
  if (!preventivoCliente) {
    await page.locator('#transition_status').selectOption('preventivo');
    await page.locator('#repair-status-form button').click();
    await page.locator('.flash-info', {hasText: 'Stato aggiornato.'}).waitFor();
    preventivoCliente = true;
  }
  return id;
}

// preparaConsegna crea due buste del manuale sul Go del confronto, apre una consegna per «Incastonatore Sintetico» e ce
// le mette (scrivendo il codice, come la pistola), senza confermarla: dà il percorso della consegna. Una volta.
async function preparaConsegna(page, base) {
  if (consegnaManuale) return consegnaManuale;
  const codici = [];
  for (const descrizione of ['Anello con zaffiro da incastonare di nuovo', 'Orecchini con due pietre da fissare']) {
    const codice = `RIP-2026-${String(etichettaManuale++).padStart(4, '0')}`;
    await bustaNuova(page, base, {cliente: 'Cliente del manuale', descrizione, codice});
    codici.push(codice);
  }
  await vai(page, base, '/handovers');
  const scelta = await page.locator('#handover-artisan-id option', {hasText: 'Incastonatore Sintetico'}).first().getAttribute('value');
  await page.locator('#handover-artisan-id').selectOption(scelta);
  await Promise.all([page.waitForURL(u => /^\/handovers\/\d+$/.test(u.pathname)), page.locator('#new-handover-form button[type=submit]').click()]);
  await page.waitForLoadState('load');
  const percorso = new URL(page.url()).pathname;
  for (const [i, codice] of codici.entries()) {
    await page.locator('#handover-bag-number').fill(codice);
    await page.locator('#handover-add-form button[type=submit]').click();
    await page.waitForFunction(x => (document.getElementById('handover-bag-count') || {}).textContent === x, String(i + 1));
  }
  consegnaManuale = percorso;
  return percorso;
}

// --- ricette --------------------------------------------------------------------------------
// Ognuna riceve la pagina già entrata e prepara quello che la schermata mostra.

// Il server SFTP finto dei due passi della copia remota (slice 196, tools/banco/sftpfinto.go): nome sulla rete interna
// del banco, porta della Storage Box, sottoaccount e cartella inventati.
const SFTP_FINTO = {host: 'sftp.esempio.invalid', porta: '23', utente: 'u000000-sub1', cartella: 'backup'};
// CHIAVE_PC_INVENTATA è la riga scritta al posto della chiave pubblica del PC, che nasce nuova a ogni giro.
const CHIAVE_PC_INVENTATA = 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIChiaveInventataDelManualeNonVera0000000000 gestrip-apparecchio';

// improntaSFTPFinto fa il primo passo della copia remota verso il server finto e aspetta l'impronta mostrata.
async function improntaSFTPFinto(page, base) {
  await vai(page, base, '/settings/backup');
  if (await page.locator('#backup-remote-key-button').count()) {
    await page.locator('#backup-remote-key-button').click();
    await page.locator('#backup-remote-pubkey').waitFor();
  }
  await page.locator('#backup-remote-form').waitFor();
  await page.locator('#backup-remote-host').fill(SFTP_FINTO.host);
  await page.locator('#backup-remote-port').fill(SFTP_FINTO.porta);
  await page.locator('#backup-remote-user').fill(SFTP_FINTO.utente);
  await page.locator('#backup-remote-dir').fill(SFTP_FINTO.cartella);
  await page.locator('#backup-remote-form-button').click();
  await page.locator('#backup-remote-seen-fingerprint').waitFor({timeout: 90000});
}

const RICETTE = {
  // La scheda della busta così com'è.
  scheda: async (page, {base, busta}) => {
    await vai(page, base, `/repairs/${busta}`);
  },
  // «Nuova riparazione» con due foto scelte dalla Galleria, prima di «Genera busta».
  'nuova-foto': async (page, {base}) => {
    await vai(page, base, '/nuova');
    await page.locator('#intake-photos').waitFor({state: 'visible'});
    await page.locator('#intake-gallery-input').setInputFiles([foto('anello-fronte.png', 2), foto('anello-retro.png', 6)]);
    await page.locator('#intake-photo-status', {hasText: '2 foto pronte per la busta.'}).waitFor();
  },
  // Tre foto caricate dalla Galleria della scheda: la sezione «Foto (3)» dopo il caricamento.
  'foto-carica': async (page, {base, busta}) => {
    await vai(page, base, `/repairs/${busta}`);
    await page.locator('#gallery-upload input[type=file]').setInputFiles([foto('collana-1.png', 4), foto('collana-2.png', 7),
      foto('collana-3.png', 9)]);
    await page.locator('#repair-photos h2', {hasText: 'Foto (3)'}).waitFor();
    await immaginiCaricate(page, '#repair-photos .miniatura-foto img');
    await attendi(3500); // «Foto caricata.» sparisce dopo 3 s
  },
  // Il visualizzatore aperto sulla prima foto della busta.
  visualizzatore: async (page, {base, busta}) => {
    await vai(page, base, `/repairs/${busta}`);
    await page.locator('#repair-photos .miniatura-foto').first().click();
    await page.locator('.gs-viewer-frame:target img').waitFor();
    await immaginiCaricate(page, '.gs-viewer-frame:target img');
  },
  // La barretta della coda mentre la prima foto sta salendo: l'invio resta trattenuto, così la
  // barretta non cambia sotto la foto.
  'coda-in-corso': async (page, {base}) => {
    await page.route(u => /^\/repairs\/\d+\/photos$/.test(u.pathname), () => {});
    await nuovaBustaConFoto(page, base);
    // Subito la busta dopo: la barretta resta in basso anche in «Nuova riparazione».
    await page.locator('#new-repair-link').click();
    await page.locator('#intake-photos').waitFor({state: 'visible'});
    await page.locator('#photo-queue .riga-coda progress').waitFor();
    await attendi(500);
  },
  // La barretta dopo un invio non riuscito (connessione interrotta): «Riprova» e ✕. I tentativi da
  // soli dopo restano trattenuti.
  'coda-errore': async (page, {base}) => {
    let primo = true;
    await page.route(u => /^\/repairs\/\d+\/photos$/.test(u.pathname), route => {
      if (primo) { primo = false; return route.abort('failed'); }
    });
    await nuovaBustaConFoto(page, base);
    await page.locator('#photo-queue .riprova-coda').waitFor();
  },
  // Impostazioni → Stampanti con le code finte del banco: le etichette QR su Etichette_QR con due
  // opzioni, l'etichetta busta su Buste-76x127. Le scelte restano per le ricette dopo.
  stampanti: async (page, {base}) => {
    await vai(page, base, '/settings/stampanti');
    await page.locator('#printers-qr-queue').selectOption('Etichette_QR');
    await page.locator('#printers-qr-options').fill('MediaTracking=Gap Darkness=8');
    await page.locator('#printers-busta-queue').selectOption('Buste-76x127');
    await page.locator('#printers-save').click();
    await page.locator('.flash-info', {hasText: 'Stampanti salvate.'}).waitFor();
    await page.locator('#printers-qr details summary').click();
  },
  // Il modulo «Etichette QR».
  etichette: async (page, {base}) => {
    await vai(page, base, '/labels');
  },
  // La domanda prima della stampa diretta delle etichette QR.
  'etichette-domanda': async (page, {base}) => {
    await vai(page, base, '/labels');
    await page.locator('#label-sheet-print-button').click();
    await page.locator('#label-sheet-print-question').waitFor();
  },
  // Il foglio mandato alla coda finta: il modulo con l'esito e il contatore aggiornato.
  'etichette-inviate': async (page, {base}) => {
    await vai(page, base, '/labels');
    await page.locator('#label-sheet-print-button').click();
    await page.locator('#label-sheet-print-yes').click();
    await page.locator('.flash-info', {hasText: 'Inviate'}).waitFor();
  },
  // La domanda dell'azzeramento del contatore (il titolare).
  'etichette-azzera': async (page, {base}) => {
    await vai(page, base, '/labels');
    await page.locator('#label-sheet-reset-button').click();
    await page.locator('#label-sheet-reset-question').waitFor();
  },
  // La pagina di firma con la firma disegnata, prima di «Conferma firma».
  'firma-pagina': async (page, {base, busta, vista}) => {
    await vai(page, base, `/repairs/${busta}/firma`);
    await tratto(page, vista === 'telefono');
  },
  // La firma confermata: la scheda con la sezione della firma. L'ora del timbro si scrive fissa.
  'firma-fatta': async (page, {base, busta, vista}) => {
    await vai(page, base, `/repairs/${busta}/firma`);
    await tratto(page, vista === 'telefono');
    await page.locator('#signature-collected-by').fill('Figlia del cliente');
    await Promise.all([page.waitForURL(`${base}/repairs/${busta}`), page.locator('#signature-save').click()]);
    await page.waitForLoadState('load');
    await page.waitForFunction(() => {
      const img = document.getElementById('repair-signature-image');
      return img && img.complete && img.naturalWidth > 0;
    });
    await page.locator('#repair-signature-stamp').evaluate(el => {
      el.textContent = el.textContent.replace(/\d{2}\/\d{2}\/\d{4} \d{2}:\d{2}/, '15/03/2026 10:30');
    });
  },
  // --- capitolo 06, la lista e il QR (slice 059): leggono e non cambiano niente ---
  // La home così com'è: contatori, campo unico, cassetto dei filtri chiuso, le prime buste.
  lista: async (page, {base}) => {
    await vai(page, base, '/');
    await fissaGiorni(page, 'main'); // le date del giorno del giro (slice 197)
  },
  // I filtri attivi (le pillole) e il cassetto aperto.
  filtri: async (page, {base}) => {
    await vai(page, base, '/?scadenza=1&stato=in_lavorazione');
    await page.locator('#repair-filter-drawer summary').click();
    await page.locator('#repair-filter-form').waitFor({state: 'visible'});
  },
  // La galleria della home, con le miniature caricate. Prima tre foto inventate su due buste della
  // prima pagina (la 26/26 fissata e la 27/26): cambia i dati, e le ricette dopo non le guardano.
  galleria: async (page, {base}) => {
    for (const [busta, foto_] of [[26, [foto('bracciale-1.png', 11), foto('bracciale-2.png', 13)]], [27, [foto('orecchini.png', 14)]]]) {
      await vai(page, base, `/repairs/${busta}`);
      await page.locator('#gallery-upload input[type=file]').setInputFiles(foto_);
      await page.locator('#repair-photos h2', {hasText: `Foto (${foto_.length})`}).waitFor();
    }
    await vai(page, base, '/?vista=galleria');
    await page.locator('#repair-gallery').waitFor();
    await immaginiCaricate(page, '#repair-gallery img');
  },
  // La ricerca per numero d'etichetta «0045»: le gemelle 0045/26 e l'etichetta dell'anno prima.
  'cerca-etichetta': async (page, {base}) => {
    await vai(page, base, '/');
    await page.locator('#repair-search-code').fill('0045');
    await Promise.all([page.waitForLoadState('load'), page.locator('#repair-search-code').press('Enter')]);
    await page.locator('#active-repair-filters').waitFor();
  },
  // Il riquadro della busta sopra la lista, con il codice scritto come lo scrive il lettore a pistola
  // (con JavaScript il modulo parte con fetch e la lista resta sotto).
  'pannello-qr': async (page, {base}) => {
    await vai(page, base, '/');
    await page.locator('#repair-search-code').fill('RIP-2026-0047');
    await page.locator('#repair-search-code').press('Enter');
    await page.locator('#qr-lookup #qr-action').waitFor({state: 'visible'});
    await page.locator('#repairs').waitFor();
  },
  // Le gemelle di un'etichetta: la scelta nello stesso riquadro.
  'gemelle-qr': async (page, {base}) => {
    await vai(page, base, '/');
    await page.locator('#repair-search-code').fill('SINT-QR-0005');
    await page.locator('#repair-search-code').press('Enter');
    await page.locator('#qr-lookup #qr-matches-count').waitFor({state: 'visible'});
  },
  // La finestra della fotocamera dopo «🔄 Cambia fotocamera», con le due fotocamere finte di
  // Chromium (un disegno, nessun QR: la finestra resta aperta). Gira nel Chromium con le fotocamere.
  fotocamera: async (page, {base}) => {
    await vai(page, base, '/');
    await page.locator('#qr-lookup-scan').click();
    await page.locator('#qr-scanner-status', {hasText: 'Inquadra'}).waitFor();
    await page.locator('#qr-scanner-switch').click();
    await page.waitForFunction(() => {
      const v = document.querySelector('#qr-scanner-modal video');
      const t = v && v.srcObject && v.srcObject.getVideoTracks()[0];
      return t && t.readyState === 'live' && t.label === 'fake_device_1' && v.readyState >= 2;
    });
    await attendi(500);
  },
  // Il 📷 di «Etichetta» su un telefono senza fotocamera: il messaggio del browser nella finestra.
  'senza-fotocamera': async (page, {base}) => {
    await vai(page, base, '/nuova');
    await page.locator('#repair-qr-code-scan').click();
    await page.locator('#qr-scanner-status', {hasText: '⚠'}).waitFor();
    await fissaGiorni(page, 'body'); // il campo data di oggi sul giorno fisso (slice 197)
  },
  // --- capitolo 09, le oreficerie e i lotti (slice 099) ---
  // «Anagrafiche» con l'oreficeria del manuale appena aggiunta e il suo messaggio. Prima delle altre del capitolo.
  'oreficerie-anagrafica': async (page, {base}) => {
    await assicuraOreficeria(page, base);
  },
  // La lista «Avviso oreficeria» con il lotto aperto oggi (lo prepara qui, la prima volta).
  'lotti-lista': async (page, {base}) => {
    await preparaLotto(page, base);
    await vai(page, base, '/ready-lots');
    await page.locator('#ready-lot-list li').first().waitFor();
    await fissaOra(page, '#ready-lot-list');
  },
  // La pagina del lotto aperto: due buste dentro, «Chiudi e invia» e una busta ancora da aggiungere.
  'lotto-pagina': async (page, {base}) => {
    const lotto = await preparaLotto(page, base);
    await vai(page, base, lotto.percorso);
    await page.locator('#ready-lot-send').waitFor();
    await fissaOra(page, 'main');
  },
  // La scheda di una busta del lotto: il riquadro «Avviso di ritiro» con «Apri il lotto».
  'scheda-in-lotto': async (page, {base}) => {
    const lotto = await preparaLotto(page, base);
    await vai(page, base, `/repairs/${lotto.busta}`);
    await page.locator('#repair-notice-in-lot').waitFor();
  },
  // Il dettaglio del lotto 1 dei dati sintetici, già inviato: link, «Reinvia all'oreficeria» e buste. Prima della
  // pagina pubblica: leggerla chiude il lotto e il reinvio sparisce.
  'storico-lotto': async (page, {base}) => {
    await vai(page, base, '/ready-lots/history/1');
    await page.locator('#ready-lot-resend').waitFor();
    await fissaOra(page, 'main');
    // Il link scade 90 giorni dopo l'invio (buste.DurataLinkLotto), un'ora più tardi per l'ora legale: fissaOra ci ha messo la data
    // dell'invio.
    await page.locator('#ready-lot-history-link').evaluate((el, [invio, scadenza]) => {
      if (!el.textContent.includes(invio)) throw new Error('scadenza del link non trovata: ' + el.textContent);
      el.textContent = el.textContent.replace(invio, scadenza);
    }, [`${GIORNO_FISSO} ${ORA_FISSA}`, '13/06/2026 11:30']);
  },
  // La pagina pubblica del lotto 1 dei dati sintetici, come la vede l'oreficeria (nessun accesso serve).
  'lotto-pubblico': async (page, {base}) => {
    await vai(page, base, '/lotto/SINTETICO-banco-lotto-14-xxxxxxx');
    await page.locator('#public-lot-greeting').waitFor();
    await fissaOra(page, 'main');
  },
  // --- capitolo 10, il dettato AI e la stima dei tempi (slice 118) ---
  // «Nuova riparazione» con l'assistente non ancora configurato: «🔒 Dettato AI» e «Inserimento riparazione».
  'dettato-spento': async (page, {base}) => {
    await vai(page, base, '/nuova');
    await page.locator('#assist-disabled').waitFor();
    await page.locator('#repair_accepted_on').fill('2026-03-15'); // la data di oggi, scritta fissa
  },
  // La scheda della busta in lavorazione con «Giorni in più» 4: l'intervallo, «su X buste» e la stima spenta per i clienti.
  'stima-scheda': async (page, {base}) => {
    const id = await preparaStima(page, base);
    await vai(page, base, `/repairs/${id}`);
    await page.locator('#repair-time-estimate', {hasText: 'su '}).waitFor();
    await fissaOra(page, '#repair-detail');
  },
  // La sezione «Stima tempi» di Impostazioni → «Negozio», con la stima spenta e il supplemento 7-8.
  'stima-impostazioni': async (page, {base}) => {
    await preparaStima(page, base);
    await vai(page, base, '/settings/shop');
    await page.locator('#estimate-today').waitFor();
  },
  // Il dettato estratto sul PC: un dettato inventato, la risposta programmata nel modello finto, il modulo aperto e
  // compilato. Le date dei campi si scrivono fisse (ricezione 15/03/2026, la consegna «fra dieci giorni» con la stessa
  // distanza).
  'dettato-estratto': async (page, {base}) => {
    await configuraAssistente(page, base);
    await vai(page, base, '/nuova');
    await modelloFinto('/_prova/risposte', [{contenuto: JSON.stringify({n: 'Giulia Esempio', b: '31',
      d: 'catenina in oro da saldare', c: 'fra dieci giorni', p: '35', a: '10'})}]);
    await estrai(page, 'Busta 31, Giulia Esempio 333 000 0001, catenina in oro da saldare, preventivo 35 euro, ' +
      'acconto 10, pronta fra dieci giorni');
    await page.evaluate(fisso => {
      const ric = document.getElementById('repair_accepted_on'), cons = document.getElementById('repair_expected_on');
      const d0 = Date.parse(ric.value);
      if (cons.value) cons.value = new Date(Date.parse(fisso) + Date.parse(cons.value) - d0).toISOString().slice(0, 10);
      ric.value = fisso;
    }, '2026-03-15');
  },
  // «Detta a voce» sul telefono: una riga scritta a mano e, in fondo, il testo del trascrittore finto (la clip è un
  // tono inventato, caricata nel campo della registrazione come la manda il pulsante).
  'dettato-voce': async (page, {base}) => {
    await configuraAssistente(page, base);
    await vai(page, base, '/nuova');
    await page.locator('#assist-mic').waitFor();
    await page.locator('#assist-text').fill('Busta 32, Luca Esempio 333 000 0002,');
    await modelloFinto('/_prova/risposte-stt', [{contenuto: 'fede in oro da allargare di una misura, pronta per sabato'}]);
    await page.locator('#assist-clip').setInputFiles({name: 'dettato.wav', mimeType: 'audio/wav', buffer: wavProva()});
    await page.locator('#assist-status', {hasText: 'Trascritto'}).waitFor();
  },
  // «Dettati per l'addestramento» accesa con un lotto in corso: una busta dal dettato chiude il lotto del banco (una busta
  // rimasta), «Avvia un nuovo lotto di 500 buste», un'altra busta dal dettato.
  'raccolta-dettati': async (page, {base}) => {
    await configuraAssistente(page, base);
    await bustaDalDettato(page, base);
    await vai(page, base, '/settings/assistente');
    page.on('dialog', d => d.accept());
    if (await page.locator('#training-refill').count()) {
      await page.locator('#training-refill').click();
      await page.locator('.flash-info', {hasText: 'Nuovo lotto avviato'}).waitFor();
    } else if (await page.locator('#training-on').count()) {
      await page.locator('#training-on').click();
      await page.locator('#training-off').waitFor();
    }
    await bustaDalDettato(page, base);
    await vai(page, base, '/settings/assistente');
    await page.locator('#training-off').waitFor();
  },
  // In fondo alla scheda del titolare: «🎙️ Escludi dalla raccolta dettati» (la raccolta è stata accesa).
  'escludi-cliente': async (page, {base, busta}) => {
    await vai(page, base, `/repairs/${busta}`);
    await page.locator('#repair-training-exclude').waitFor();
  },
  // --- capitolo 11, il backup (slice 132) ---
  // Il Go del confronto non ha il file dell'apparecchio (niente chiavetta) e gira senza lavori automatici: la pagina
  // dice «non configurata» e il riquadro rosso tace. Dalla slice 196 i due passi della copia remota si fanno lì con il
  // server SFTP finto (sftp.esempio.invalid, acceso da banco manuale), il riquadro rosso sul Go dei backup (la chiavetta
  // configurata che manca, SUL_GO_BACKUP) e la copia isolata su un ripristino vero (SUL_GO_ISOLATO): gomanuale.go.
  // La pagina Impostazioni → Backup così com'è (il ritaglio salta la nota dei lavori spenti, solo del banco).
  'backup-pagina': async (page, {base}) => {
    await vai(page, base, '/settings/backup');
    await page.locator('#backup-status').waitFor();
    await page.locator('#backup-hour-form').waitFor(); // il campo dell'ora con «Salva» (slice 133b), dentro #backup-status
    await page.locator('#backup-restore-test').waitFor();
  },
  // La sezione «Copia remota» prima della chiave del PC: «Crea la chiave del PC» e il primo passo.
  'copia-remota': async (page, {base}) => {
    await vai(page, base, '/settings/backup');
    await page.locator('#backup-remote-key-button').waitFor();
    await page.locator('#backup-remote-form').waitFor();
  },
  // «Crea la chiave del PC» premuto (cambia i dati: dopo, il Go del banco ha la sua chiave SFTP). La
  // chiave nasce nuova a ogni giro: nella casella si scrive fissa una riga inventata, come l'ora della firma.
  'copia-remota-chiave': async (page, {base}) => {
    await vai(page, base, '/settings/backup');
    if (await page.locator('#backup-remote-key-button').count()) {
      await page.locator('#backup-remote-key-button').click();
    }
    await page.locator('#backup-remote-pubkey').waitFor();
    await page.locator('#backup-remote-pubkey').evaluate((el, k) => {
      el.value = k;
    }, CHIAVE_PC_INVENTATA);
  },
  // Il primo passo della copia remota sul server SFTP finto (slice 196): l'impronta mostrata, il modulo della conferma.
  // L'impronta è sempre la stessa (la chiave del server finto è fissa).
  'copia-remota-impronta': async (page, {base}) => {
    await improntaSFTPFinto(page, base);
  },
  // Il secondo passo: l'impronta riscritta e «Prova collegamento e salva»; la sezione mostra la configurazione salvata
  // (cambia i dati del Go del confronto: dopo, la copia remota è configurata). La chiave del PC si scrive inventata
  // come nella figura 11.3.
  'copia-remota-salvata': async (page, {base}) => {
    await improntaSFTPFinto(page, base);
    const impronta = (await page.locator('#backup-remote-seen-fingerprint').innerText()).trim();
    await page.locator('#backup-remote-fingerprint').fill(impronta);
    await page.locator('#backup-remote-confirm-button').click();
    await page.locator('#backup-remote-saved').waitFor({timeout: 90000});
    await page.locator('#backup-remote-pubkey').evaluate((el, k) => { el.value = k; }, CHIAVE_PC_INVENTATA);
  },
  // Il riquadro rosso del titolare sul Go dei backup (SUL_GO_BACKUP): la chiavetta configurata non c'è.
  'backup-riquadro': async (page, {base}) => {
    await vai(page, base, '/');
    await page.locator('#backup-alarm li').first().waitFor();
  },
  // Il riquadro giallo della copia isolata (SUL_GO_ISOLATO), sulla lista.
  'copia-isolata': async (page, {base}) => {
    await vai(page, base, '/');
    await page.locator('#isolated-copy').waitFor();
  },
  // La pagina «Conferma del ripristino» della copia isolata: avviso, archivio e ore (scritti fissi: cambiano a ogni giro),
  // cosa si riaccende. I messaggi in coda e la parola restano fuori dal ritaglio.
  'ripristino-conferma': async (page, {base}) => {
    await vai(page, base, '/settings/backup/ripristino');
    await page.locator('#restore-status').waitFor();
    await page.evaluate(([giorno, ora]) => {
      const a = document.querySelector('#restore-archive');
      a.textContent = a.textContent.replace(/\d{8}T\d{6}Z/, '20260315T013000Z');
      document.querySelector('#restore-captured').textContent = `${giorno} 02:30`;
      document.querySelector('#restore-restored').textContent = `${giorno} ${ora}`;
    }, [GIORNO_FISSO, ORA_FISSA]);
  },
  // --- capitolo 12, il cestino e la conservazione delle foto (slice 146) ---
  // Sul Go del confronto la busta buttata ha tutti i giorni della finestra e la conservazione non scrive avvisi: dalla
  // slice 196 la riga a finestra scaduta e l'avviso della conservazione stanno sul Go dei backup (SUL_GO_BACKUP), dove
  // banco manuale li ha preparati con le funzioni del programma (gomanuale.go). Le domande di conferma sono finestre del
  // browser: non si fotografano.
  // La pagina «🗑 Cestino» con la busta del manuale appena buttata; «cestinato il» con l'ora scritta fissa.
  'cestino-pagina': async (page, {base}) => {
    const id = await preparaCestino(page, base);
    await vai(page, base, '/cestino');
    await page.locator(`#trash-repair-${id}`).waitFor();
    await fissaOra(page, 'main');
  },
  // Sul Go dei backup: la busta nel cestino da 45 giorni, «Finestra scaduta» ed «Elimina definitivamente»; il clic (la
  // domanda si accetta) è rifiutato perché non c'è un backup verificato. «cestinato il» spostato sul giorno fisso.
  'cestino-scaduta': async (page, {base}) => {
    await vai(page, base, '/cestino');
    const riga = page.locator('li.cestino-voce', {has: page.locator('.cestino-scaduta')}).first();
    await riga.locator('[id^="purge-repair-"]').waitFor();
    page.once('dialog', d => d.accept());
    await riga.locator('[id^="purge-repair-"]').click();
    await page.locator('.flash-errore', {hasText: 'Serve un backup verificato dopo il cestinamento.'}).waitFor();
    await page.locator('li.cestino-voce .cestino-scaduta').first().waitFor();
    await fissaGiorni(page, 'main');
  },
  // Sul Go dei backup: il registro attività con l'attore della conservazione («retention»), con l'avviso della D-130.
  // L'ora (con i secondi) si scrive fissa.
  'registro-conservazione': async (page, {base}) => {
    await vai(page, base, '/audit?actor=retention');
    await page.locator('#audit-table tbody tr').first().waitFor();
    await page.locator('#audit-table').evaluate((el, fisso) => {
      const w = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
      for (let n = w.nextNode(); n; n = w.nextNode()) {
        n.textContent = n.textContent.replace(/\d{2}\/\d{2}\/\d{4} \d{2}:\d{2}:\d{2}/g, fisso);
      }
    }, `${GIORNO_FISSO} 03:10:00`);
  },
  // Impostazioni → «Cestino» così com'è (30 giorni se nessuno li ha cambiati).
  'cestino-durata': async (page, {base}) => {
    await vai(page, base, '/settings/cestino');
    await page.locator('#trash-form').waitFor();
  },
  // Impostazioni → «Foto» («Ritenzione foto») così com'è (12 e 24 mesi).
  'conservazione-foto': async (page, {base}) => {
    await vai(page, base, '/settings/retention-foto');
    await page.locator('#photo-retention-form').waitFor();
  },
  // Il registro attività filtrato su repair.trashed: la riga della busta del manuale. L'ora (con i secondi) si scrive fissa.
  'registro-cestino': async (page, {base}) => {
    await preparaCestino(page, base);
    await vai(page, base, '/audit?action=repair.trashed');
    await page.locator('#audit-table tbody tr').first().waitFor();
    await page.locator('#audit-table').evaluate((el, fisso) => {
      const w = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
      for (let n = w.nextNode(); n; n = w.nextNode()) {
        n.textContent = n.textContent.replace(/\d{2}\/\d{2}\/\d{4} \d{2}:\d{2}:\d{2}/g, fisso);
      }
    }, `${GIORNO_FISSO} ${ORA_FISSA}:00`);
  },
  // --- capitolo 13, le vendite con garanzia (slice 160) ---
  // Sul Go con l'indirizzo pubblico (SUL_GO_CON_INDIRIZZO). Una vendita del manuale fa tutto il giro, una ricetta dopo
  // l'altra: bozza con due foto, emissione, chiusura con «Reso», cestino. Le domande di conferma, il PDF e l'eliminazione
  // definitiva restano a parole nel capitolo; la correzione e la revoca sono sulla vendita della garanzia (slice 197).
  // «Nuova vendita» compilata e non salvata: non cambia i dati.
  'vendita-bozza': async (page, {base}) => {
    await vai(page, base, '/sales/nuova');
    await compilaVendita(page, VENDITA_MANUALE);
  },
  // La bozza salvata con le due foto: il riquadro «Bozza non emessa» e la griglia con «Rimuovi foto N».
  'vendita-foto': async (page, {base}) => {
    const id = await preparaBozzaVendita(page, base);
    await vai(page, base, `/sales/${id}`);
    await immaginiCaricate(page, '#staff-photos img');
  },
  // Sotto il modulo della bozza: «Foto salvate: 2 / 6», il campo, «Salva foto», «Emetti dati salvati» e «Elimina bozza».
  'vendita-foto-modulo': async (page, {base}) => {
    const id = await preparaBozzaVendita(page, base);
    await vai(page, base, `/sales/${id}`);
    await page.locator('#photo-count', {hasText: '2 / 6'}).waitFor();
  },
  // «Emetti dati salvati» con la domanda accettata: la scheda subito dopo, con «Link mostrato una volta:». Il riquadro si
  // vede una volta sola, quindi questa ricetta è l'unica che emette; il link si riscrive con l'indirizzo e il token
  // inventati (LINK_MANUALE) prima della foto: il token vero cambia a ogni giro e non va in un'immagine.
  'vendita-emessa': async (page, {base}) => {
    const id = await preparaBozzaVendita(page, base);
    if (venditaEmessa) throw new Error('la vendita del manuale è già emessa');
    await vai(page, base, `/sales/${id}`);
    page.once('dialog', d => d.accept());
    await page.locator('#issue-sale').click();
    await page.locator('#issued-public-link a').waitFor();
    venditaEmessa = true;
    tokenManuale = tokenDelLink(await page.locator('#issued-public-link a').getAttribute('href'));
    await page.locator('#issued-public-link a').evaluate((a, link) => { a.href = link; a.textContent = link; }, LINK_MANUALE);
  },
  // La scheda emessa ricaricata (il link non c'è più), del titolare: «Chiudi vendita e disattiva garanzia» con la data
  // scritta fissa, «Documento PDF con QR» con il campo del token vuoto, la revisione con «Revoca link».
  'vendita-scheda-emessa': async (page, {base}) => {
    const id = await preparaVenditaEmessa();
    await vai(page, base, `/sales/${id}`);
    await page.locator('#close-form').waitFor();
    await page.locator('#closure_closed_on').fill(GIORNO_CHIUSURA);
  },
  // Chiusa con «Reso» (data e motivo scritti fissi; la domanda si accetta): il riquadro con «Reso» e la riga della
  // chiusura, e sotto «Riapri la vendita». Cambia i dati: una volta per giro.
  'vendita-chiusa': async (page, {base}) => {
    const id = await preparaVenditaChiusa(page, base);
    await vai(page, base, `/sales/${id}`);
    await page.locator('#reopen-form').waitFor();
    await immaginiCaricate(page, '#staff-photos img');
  },
  // Il registro con una seconda bozza del manuale, la vendita del manuale chiusa e la vendita dei dati sintetici.
  'vendite-registro': async (page, {base}) => {
    await preparaVenditaChiusa(page, base);
    if (!secondaBozza) {
      await vai(page, base, '/sales/nuova');
      await compilaVendita(page, SECONDA_BOZZA);
      await page.locator('#sale-form button[type=submit]').click();
      await page.locator('#flash-info, .flash-info', {hasText: 'Vendita salvata.'}).first().waitFor();
      secondaBozza = true;
    }
    await vai(page, base, '/sales');
    await page.locator('#sales a').first().waitFor();
  },
  // «🗑 Sposta nel cestino» sulla vendita chiusa (la domanda si accetta), poi la pagina «🗑 Cestino» con la riga «Vendita»;
  // «cestinato il» con l'ora scritta fissa.
  'vendite-cestino': async (page, {base}) => {
    const id = await preparaVenditaChiusa(page, base);
    await vai(page, base, `/sales/${id}`);
    page.once('dialog', d => d.accept());
    await Promise.all([page.waitForURL(u => u.pathname === '/sales'), page.locator('#trash-sale').click()]);
    await page.locator('#flash-info, .flash-info', {hasText: 'Vendita spostata nel cestino.'}).first().waitFor();
    venditaNelCestino = true;
    await vai(page, base, '/cestino');
    await page.locator(`#trash-sale-${id}`).waitFor();
    await fissaOra(page, 'main');
  },
  // --- capitolo 13, cosa vede l'acquirente (slice 168): pagine pubbliche /w/, sul Go con l'indirizzo pubblico ---
  // La revisione più recente (Revisione 2) della vendita della garanzia: striscia verde, foto, condizioni, contatti.
  'garanzia-valida': async (page, {base}) => {
    const g = await preparaGaranzia(page, base);
    await paginaGaranzia(page, base, g.nuovo);
  },
  // La Revisione 1 dopo la correzione: «Versione sostituita» e «Consulta la versione corrente».
  'garanzia-sostituita': async (page, {base}) => {
    const g = await preparaGaranzia(page, base);
    await paginaGaranzia(page, base, g.vecchio);
    await page.locator('#replaced-notice a').waitFor();
  },
  // La striscia gialla: la vendita del 10/01/2025 con 12 mesi, emessa qui (una volta per giro).
  'garanzia-terminata': async (page, {base}) => {
    if (!tokenScaduta) tokenScaduta = (await emettiEToken(page, base, VENDITA_SCADUTA, [])).token;
    await paginaGaranzia(page, base, tokenScaduta);
    await page.locator('#sale-public-banner.garanzia-terminata').waitFor();
  },
  // La striscia rossa: la vendita della garanzia chiusa con «Reso» (la domanda si accetta), vista dalla Revisione 2.
  'garanzia-chiusa': async (page, {base}) => {
    const g = await preparaGaranzia(page, base);
    if (!garanziaChiusa) {
      await vai(page, base, `/sales/${g.id}`);
      await page.locator('#closure_operation').selectOption('return');
      await page.locator('#closure_closed_on').fill(GIORNO_CHIUSURA);
      await page.locator('#closure_reason').fill('Il bracciale è tornato indietro: era troppo lungo.');
      page.once('dialog', d => d.accept());
      await page.locator('#close-form button[type=submit]').click();
      await page.locator('#flash-info, .flash-info', {hasText: 'Vendita salvata.'}).first().waitFor();
      garanziaChiusa = true;
    }
    await paginaGaranzia(page, base, g.nuovo);
    await page.locator('#sale-public-banner.garanzia-non-attiva').waitFor();
  },
  // La scheda della vendita della garanzia (emessa e corretta, Revisione 2), del titolare: il modulo della correzione con
  // i dati della vendita, senza le note interne, e «Emetti correzione» (non si preme). Prima di garanzia-chiusa: una
  // vendita chiusa non ha il modulo (slice 197).
  'vendita-correzione': async (page, {base}) => {
    const g = await preparaGaranzia(page, base);
    await vai(page, base, `/sales/${g.id}`);
    await page.locator('#sale-form button', {hasText: 'Emetti correzione'}).waitFor();
  },
  // Le revisioni della vendita della garanzia dopo la revoca del link della Revisione 1 (motivo inventato, la domanda si
  // accetta; una volta per giro): la riga «Link revocato il …» (data spostata sul giorno fisso) e, sotto la Revisione 2,
  // l'avviso della versione più recente sopra «Motivo della revoca» e «Revoca link» (non premuto). Dopo
  // garanzia-sostituita, che fotografa la Revisione 1 ancora valida; la Revisione 2 delle altre figure non cambia (slice 197).
  'vendita-revoca': async (page, {base}) => {
    const g = await preparaGaranzia(page, base);
    await vai(page, base, `/sales/${g.id}`);
    if (!revocaFatta) {
      const rev1 = page.locator('#sale-revisions li', {hasText: 'Revisione 1 ·'});
      await rev1.locator('textarea').fill(MOTIVO_REVOCA);
      page.once('dialog', d => d.accept());
      await rev1.locator('button', {hasText: 'Revoca link'}).click();
      await page.locator('#flash-info, .flash-info', {hasText: 'Link revocato.'}).first().waitFor();
      revocaFatta = true;
      await vai(page, base, `/sales/${g.id}`);
    }
    await page.locator('#sale-revisions .vendita-revoca').waitFor();
    await page.locator('#sale-revisions .vendita-revoca-avviso').waitFor();
    await fissaGiorni(page, '#sale-revisions');
  },
  // Sulla copia isolata (SUL_GO_ISOLATO, slice 197): la vendita inventata emessa e buttata nel cestino 45 giorni fa da
  // banco manuale con le funzioni del programma (gomanuale.go), con «Finestra scaduta» ed «Elimina definitivamente» (non
  // premuto: il rifiuto è quello delle buste, figura 12.4). «cestinato il» spostato sul giorno fisso.
  'vendita-cestino-scaduta': async (page, {base}) => {
    await vai(page, base, '/cestino');
    await page.locator('li[id^="trash-sale-"] .cestino-scaduta').first().waitFor();
    await page.locator('li[id^="trash-sale-"] [id^="purge-sale-"]').first().waitFor();
    await fissaGiorni(page, 'main');
  },
  // Sul Go del confronto (slice 197): la pagina di un QR del vecchio programma delle garanzie, /g/<id>?t=&exp=, con la
  // firma del segreto Flask sintetico del banco (la stessa dello scenario garanzia-flask, scadenza nel 2100) sulla vendita
  // sintetica (15/10/2026, 12 mesi: striscia verde fino al 15/10/2027, poi gialla). È la revisione più recente, senza
  // «Versione sostituita». La pagina scrive la sua riga nel registro (una per vendita): nessuna figura la guarda.
  'garanzia-vecchio-qr': async (page, {base}) => {
    await paginaGaranzia(page, base, null, QR_VECCHIO_SINTETICO);
    if (await page.locator('#replaced-notice').count() !== 0) throw new Error('la pagina del vecchio QR dice «Versione sostituita»');
  },
  // Il rifiuto «Documento non disponibile»: il link della vendita del manuale, nel cestino da vendite-cestino. La pagina
  // è il solo testo (un 404 senza tipo): si fotografa solo la cima della finestra, alta 100 px CSS (200 px nel PNG), perché il
  // resto è bianco (coordinatore, 07/12/2026, dopo il controllo a occhio di Stefano).
  'garanzia-rifiuto': async (page, {base}) => {
    if (!tokenManuale || !venditaNelCestino) throw new Error('la vendita del manuale non è nel cestino (ricette vendita-emessa e vendite-cestino)');
    const r = await page.goto(`${base}/w/${tokenManuale}`);
    if (r.status() !== 404) throw new Error(`rifiuto atteso, risposta ${r.status()}`);
    await page.waitForFunction(() => !!document.body && document.body.innerText.includes('Documento non disponibile'));
    await page.setViewportSize({width: page.viewportSize().width, height: 100});
  },
  // «Assistente e dettatura» come la prepara chi installa: i due servizi sulla stessa macchina (127.0.0.1) con una chiave
  // inventata, salvata (la casella resta vuota), e qualche parola del negozio. Dopo tutte le ricette del dettato: dopo, il
  // dettato non risponde più.
  'assistente-configurato': async (page, {base}) => {
    await vai(page, base, '/settings/assistente');
    await page.locator('#ai_endpoint').fill('http://127.0.0.1:8081');
    await page.locator('#ai_model').fill('estrattore-buste');
    await page.locator('#ai_api_key').fill('chiave-inventata-del-manuale');
    await page.locator('#ai-form button[type=submit]').click();
    await page.locator('.flash-info', {hasText: 'Impostazione salvata.'}).waitFor();
    await page.locator('#stt_endpoint').fill('http://127.0.0.1:8082');
    await page.locator('#stt_api_key').fill('chiave-inventata-del-manuale');
    await page.locator('#stt_glossary').fill('maglia veneziana\nchiusura a moschettone\nOreficeria del manuale');
    await page.locator('#stt-form button[type=submit]').click();
    await page.locator('.flash-info', {hasText: 'Impostazione salvata.'}).waitFor();
    await vai(page, base, '/settings/assistente');
    await page.locator('#ai-state', {hasText: 'Configurato'}).waitFor();
  },
  // --- capitolo 14, l'amministrazione (slice 177) ---
  // Impostazioni → «Utenti» subito dopo «Aggiungi e genera il link» (un account Staff inventato, sul Go con l'indirizzo
  // pubblico: cambia i dati, una volta per giro). Il link si legge (tokenInvito) e si riscrive con LINK_INVITO; le date
  // dell'ultimo accesso e l'email del titolare si scrivono fisse.
  'utenti-invito': async (page, {base}) => {
    if (tokenInvito) throw new Error("l'invito del manuale è già fatto");
    await vai(page, base, '/settings/utenti');
    await page.locator('#user-invite-form [name="user[email]"]').fill(EMAIL_INVITO);
    await page.locator('#user-invite-form [name="user[display_name]"]').fill('Giulia Esempio');
    await page.locator('#user-invite-form [name="user[role]"]').selectOption('dipendente');
    await page.locator('#user-invite-form button').click();
    const riga = page.locator('#invitation-link p').nth(1);
    await riga.waitFor();
    const m = (await riga.textContent()).trim().match(/\/invito\/([A-Za-z0-9_-]+)$/);
    if (!m) throw new Error("link d'invito di forma diversa");
    tokenInvito = m[1];
    await riga.evaluate((p, link) => { p.textContent = link; }, LINK_INVITO);
    await fissaEmailTitolare(page, '.flash-info, main');
    await fissaOra(page, 'main');
  },
  // La pagina «Scegli la tua password» aperta dal link d'invito, senza accesso (come la vede la persona invitata).
  'invito-pagina': async (page, {base}) => {
    if (!tokenInvito) throw new Error("manca l'invito del manuale (ricetta utenti-invito)");
    await fuori(page);
    await vai(page, base, `/invito/${tokenInvito}`);
    await page.locator('form[action^="/invito/"]').waitFor();
  },
  // «Hai dimenticato la password?» senza accesso; «Invia link reset» non si preme.
  'password-dimenticata': async (page, {base}) => {
    await fuori(page);
    await vai(page, base, '/reset-request');
    await page.locator('#reset-request-form').waitFor();
  },
  // Sul Go dei backup (SUL_GO_BACKUP, slice 197): «Scegli una nuova password» aperta, senza accesso, dal link della
  // password dimenticata che banco manuale ha creato con la funzione di `gestrip reset-link` (gomanuale.go). Il token si
  // legge dal file privato montato in /banco/cred/reset e non va mai in una foto né in un messaggio; l'email del titolare
  // si scrive fissa. «Salva nuova password» non si preme. Prima di reset-inviata, che annulla il link.
  'reset-nuova': async (page, {base}) => {
    const token = await filePrivato('/banco/cred/reset');
    await fuori(page);
    await vai(page, base, `/reset/${token}`);
    await page.locator('form[action^="/reset/"]').waitFor();
    await fissaEmailTitolare(page, 'main');
  },
  // Sul Go dei backup: «Invia link reset» premuto, senza accesso: «Richiesta inviata». Il Go dei backup non ha canali, il
  // messaggio non parte (la pagina lo dice lo stesso, apposta) e il link nuovo annulla quello di reset-nuova.
  'reset-inviata': async (page, {base}) => {
    await fuori(page);
    await vai(page, base, '/reset-request');
    await Promise.all([page.waitForLoadState('load'), page.locator('#reset-request-form button').click()]);
    await page.locator('#reset-sent').waitFor();
  },
  // Sul Go dei backup: Impostazioni → «Utenti» con «Mostra disattivati» aperto: l'account Staff inventato che banco manuale
  // ha invitato e disattivato con le funzioni del programma, sotto «Nascondi disattivati (1)». Email del titolare e date
  // dell'ultimo accesso scritte fisse.
  'utenti-disattivati': async (page, {base}) => {
    await vai(page, base, '/settings/utenti?disattivati=1');
    await page.locator('#users-deactivated table tbody tr').first().waitFor();
    await fissaEmailTitolare(page, 'main');
    await fissaOra(page, 'main');
  },
  // --- capitolo 15, gli aggiornamenti (slice 218b) ---
  // Sul Go dei backup (SUL_GO_BACKUP), con gli stati che banco manuale ha preparato prima dell'avvio con le funzioni del
  // programma e con gestrip notte vero (tools/banco/goaggiornamenti.go). Solo ritagli: le righe in alto della pagina
  // direbbero «sviluppo» e «lavori automatici spenti», che su un PC del negozio non si vedono.
  // La riga «Ultima operazione del giornale»: l'aggiornamento rimasto a metà, risolto a mano dal tecnico (data e ora sono
  // quelle fisse dei semi).
  'aggiornamenti-giornale-risolto': async (page, {base}) => {
    await vai(page, base, '/settings/aggiornamenti');
    await page.locator('#updates-journal', {hasText: 'Risolta a mano da chi ti aiuta con GestRip'}).waitFor();
    await etichettaDellaRiga(page, 7, 'Ultima operazione del giornale');
  },
  // La riga «Ultimo scambio dell'aiutante» dopo il ritorno automatico alla versione di prima (data e ora fisse dei semi).
  'aggiornamenti-ritorno-automatico': async (page, {base}) => {
    await vai(page, base, '/settings/aggiornamenti');
    await page.locator('#updates-state', {hasText: 'tornato da solo alla versione di prima'}).waitFor();
    await etichettaDellaRiga(page, 8, "Ultimo scambio dell'aiutante");
  },
  // Il riquadro «Aggiorna stanotte» con la prenotazione fatta decadere da gestrip notte (la cartella dei download non
  // c'è): la data e l'ora del giro si scrivono fisse, il giorno fisso alle 23:00 (quando parte gestrip notte).
  'aggiornamenti-decaduta': async (page, {base}) => {
    await vai(page, base, '/settings/aggiornamenti');
    await page.locator('#updates-night-lapsed').waitFor();
    const cambiato = await page.locator('#updates-night-lapsed').evaluate((el, quando) => {
      const prima = el.textContent;
      el.textContent = prima.replace(/\(il \d{2}\/\d{2}\/\d{4} alle \d{2}:\d{2}\)/, `(il ${quando})`);
      return el.textContent !== prima;
    }, `${GIORNO_FISSO} alle 23:00`);
    // Come etichettaDellaRiga: senza la data e l'ora della notte del giro la figura cambierebbe a ogni giro.
    if (!cambiato) throw new Error('«Decaduta»: data e ora della notte non trovate, non si scrivono fisse');
  },
  // «Torna alla versione di prima» senza un aggiornamento da disfare, con il motivo per il tecnico (nel container non c'è
  // la cartella delle versioni).
  'torna-indietro-niente': async (page, {base}) => {
    await vai(page, base, '/settings/aggiornamenti/torna-indietro');
    await page.locator('#rollback-nothing').waitFor();
  },
  // Impostazioni → «Negozio», sezione «Profilo negozio» così com'è (i dati del negozio sintetico).
  'negozio-profilo': async (page, {base}) => {
    await vai(page, base, '/settings/shop');
    await page.locator('#shop-form').waitFor();
  },
  // La sezione «Operatività» così com'è.
  'negozio-operativita': async (page, {base}) => {
    await vai(page, base, '/settings/shop');
    await page.locator('#operator-form').waitFor();
  },
  // «Carica logo e rigenera le icone» con un logo inventato (l'anello dorato delle foto, quadrato), «Centrato su sfondo»:
  // cambia i dati (il logo della barra e le icone), una volta per giro. Si fotografa la sezione con l'anteprima nuova.
  'negozio-logo': async (page, {base}) => {
    await vai(page, base, '/settings/shop');
    if (!logoCaricato) {
      await page.locator('#logo-file').setInputFiles({name: 'logo.png', mimeType: 'image/png', buffer: fotoOggetto(512, 512, 4)});
      await page.locator('#logo-mode').selectOption({label: 'Centrato su sfondo'});
      await page.locator('#logo-form button[type=submit]').click();
      await page.locator('.flash-info', {hasText: 'Logo aggiornato.'}).waitFor();
      logoCaricato = true;
    }
    await immaginiCaricate(page, '#logo-preview');
  },
  // «Salva colori» con uno sfondo blu petrolio, il testo color crema e il logo a 48 px: cambia i dati (la barra di tutte le
  // pagine), una volta per giro. Si fotografa la sezione con l'anteprima.
  'negozio-colori': async (page, {base}) => {
    await vai(page, base, '/settings/shop');
    if (!coloriSalvati) {
      await page.locator('#appearance-bg').fill('#2f4858');
      await page.locator('#appearance-text').fill('#fdf6e3');
      await page.locator('#appearance-size').fill('48');
      await page.locator('#appearance-form button[type=submit]').click();
      await page.locator('.flash-info', {hasText: 'Aspetto della barra aggiornato.'}).waitFor();
      coloriSalvati = true;
    }
    await immaginiCaricate(page, '#navbar-mockup img');
  },
  // La barra in cima alla lista, sul telefono, con il logo e i colori delle due ricette prima.
  'barra-telefono': async (page, {base}) => {
    if (!logoCaricato || !coloriSalvati) throw new Error('mancano il logo o i colori del manuale (ricette negozio-logo e negozio-colori)');
    await vai(page, base, '/');
    await immaginiCaricate(page, 'header.navbar img');
  },
  // --- capitolo 01, la nuova busta (slice 194) ---
  // Il modulo aperto e compilato con la busta del manuale, prima di «Genera busta» (le date scritte fisse): non salva.
  'nuova-modulo': async (page, {base}) => {
    await compilaNuova(page, base, {...BUSTA_MANUALE, codice: '0145/26', ricevuta: GIORNO_FISSO_ISO, consegna: '2026-03-25'});
  },
  // «Genera busta» con l'etichetta vuota: l'avviso «⚠ Manca il codice QR…» e «Genera busta senza QR». Non salva.
  'nuova-senza-etichetta': async (page, {base}) => {
    await compilaNuova(page, base, {...BUSTA_MANUALE, codice: ''});
    await page.locator('#new-repair-form button[type=submit]').click();
    await page.locator('#intake-qr-warning').waitFor();
    await page.locator('#manual-intake').evaluate(d => { d.open = true; });
  },
  // «Genera busta» con l'etichetta 0047/26 della 26/26 dei dati sintetici, ancora aperta: l'avviso delle gemelle. Non salva.
  'nuova-etichetta-usata': async (page, {base}) => {
    await compilaNuova(page, base, {...BUSTA_MANUALE, codice: '0047/26'});
    await page.locator('#new-repair-form button[type=submit]').click();
    await page.locator('#intake-qr-twins').waitFor();
    await page.locator('#manual-intake').evaluate(d => { d.open = true; });
  },
  // «Genera busta» senza foto: la domanda «Questa riparazione non ha foto…». Qui il POST parte com'è, senza il
  // «Salva senza foto» che il contesto aggiunge a ogni busta nuova (senzaFotoGiaDetto): la rotta della pagina viene prima
  // di quella del contesto. Non salva.
  'nuova-senza-foto': async (page, {base}) => {
    await page.route(u => u.origin === base && u.pathname === '/nuova', route => route.continue());
    await compilaNuova(page, base, BUSTA_MANUALE);
    await page.locator('#new-repair-form button[type=submit]').click();
    await page.locator('#intake-no-photos').waitFor();
    await page.locator('#manual-intake').evaluate(d => { d.open = true; });
  },
  // Sul Go con l'indirizzo pubblico: la busta del manuale salvata, la lista con «Busta 0145/26 salvata» e il link del
  // cliente mostrato una volta, riscritto con LINK_CLIENTE (il token vero resta in tokenCliente). Cambia i dati: una volta.
  'nuova-salvata': async (page, {base}) => {
    if (tokenCliente) throw new Error('la busta del manuale con il link è già salvata');
    await compilaNuova(page, base, {...BUSTA_MANUALE, consegna: giornoRoma(-10)});
    await page.locator('#new-repair-form button[type=submit]').click();
    await page.locator('.flash-info', {hasText: 'salvata'}).first().waitFor();
    const riga = page.locator('#public-link');
    await riga.waitFor();
    const m = (await riga.textContent()).trim().match(/\/r\/([A-Za-z0-9_-]+)$/);
    if (!m) throw new Error('link del cliente di forma diversa');
    tokenCliente = m[1];
    await riga.evaluate((p, link) => { p.textContent = link; }, LINK_CLIENTE);
  },
  // --- capitolo 02, la scheda della busta (slice 194) ---
  // Il titolo della 23/26 con l'avviso della stessa etichetta sulla 24/26, ancora aperta (date spostate sul giorno fisso).
  'scheda-gemelle': async (page, {base, busta}) => {
    await vai(page, base, `/repairs/${busta}`);
    await page.locator('#repair-label-twins-open').waitFor();
    await fissaGiorni(page, '#repair-label-twins');
  },
  // Il riquadro «🤝 Preventivo» della 9/26 dei dati sintetici, confermato dal cliente (date spostate sul giorno fisso).
  'scheda-preventivo': async (page, {base, busta}) => {
    await vai(page, base, `/repairs/${busta}`);
    await page.locator('#repair-quote-approved').waitFor();
    await fissaGiorni(page, '#repair-quote');
  },
  // «Riapri la busta» della 37/26 dei dati sintetici, consegnata (solo la vista: non si preme).
  'scheda-riapri': async (page, {base, busta}) => {
    await vai(page, base, `/repairs/${busta}`);
    await page.locator('#repair-reopen-form').waitFor();
  },
  // La scheda della busta del manuale appena salvata sul Go del confronto: titolo, «Dati riparazione», azioni e «Cambia
  // stato». Salva la busta (una volta); ricezione oggi e consegna fra dieci giorni diventano 15/03 e 25/03/2026.
  'scheda-dati': async (page, {base}) => {
    const id = await preparaBustaScheda(page, base);
    await vai(page, base, `/repairs/${id}`);
    await page.locator('#repair-status-form').waitFor();
    await fissaGiorni(page, '#repair-detail');
  },
  // «Modifica riparazione» della busta del manuale, aperta e non salvata (date spostate sul giorno fisso).
  'scheda-modifica': async (page, {base}) => {
    const id = await preparaBustaScheda(page, base);
    await vai(page, base, `/repairs/${id}?modifica=1`);
    await page.locator('#save-repair').waitFor();
    await fissaGiorni(page, '#repair-form');
  },
  // «⏳ Metti in attesa» con un motivo sulla busta del manuale: il riquadro «⏳ In attesa risposta cliente». Cambia i dati:
  // una volta, dopo scheda-dati e scheda-modifica.
  'scheda-attesa': async (page, {base}) => {
    const id = await preparaBustaScheda(page, base);
    await vai(page, base, `/repairs/${id}`);
    if (!attesaScheda) {
      await page.locator('#repair-waiting-control summary').click();
      await page.locator('#waiting_motivo').fill('Quale zaffiro preferisce: più chiaro o più scuro?');
      await page.locator('#repair-waiting-form button[type=submit]').click();
      await page.locator('.flash-info', {hasText: 'attesa'}).first().waitFor();
      attesaScheda = true;
    }
    await page.locator('#repair-waiting').waitFor();
    await fissaGiorni(page, '#repair-waiting');
  },
  // --- capitolo 08, gli artigiani (slice 194) ---
  // «Anagrafiche», riquadro «Artigiani» con i due artigiani dei dati sintetici.
  'artigiani-anagrafica': async (page, {base}) => {
    await vai(page, base, '/settings/anagrafiche');
    await page.locator('#new-artisan-form').waitFor();
  },
  // La 4/26 dei dati sintetici, fuori bottega da «Laboratorio Sintetico»: «✓ Segna rientrata» aperto, esito «Fatto» e
  // una nota scritta, prima di «Conferma rientro» (non si preme).
  'rientro-modulo': async (page, {base, busta}) => {
    await vai(page, base, `/repairs/${busta}`);
    await page.locator('#return-from-artisan').click();
    await page.locator('#repair-return-form').waitFor({state: 'visible'});
    await page.locator('#return_note_artigiano').fill('Pietra fissata di nuovo, griffe ripassate.');
  },
  // «⏰ Solleciti pendenti» così com'è: i giorni fuori si contano dal giorno fisso, come le date delle altre figure.
  'solleciti-pendenti': async (page, {base}) => {
    await vai(page, base, '/handovers/reminders');
    await page.locator('.solleciti-buste li').first().waitFor();
    await page.locator('.solleciti-buste .sotto-in-linea').evaluateAll((righe, scarto) => {
      for (const r of righe) r.textContent = r.textContent.replace(/^(\d+)gg$/, (_, n) => `${Number(n) - scarto}gg`);
    }, scartoGiorni());
    await fissaGiorni(page, 'main');
  },
  // La pagina dell'artigiano della 4/26, dal vecchio link firmato dei dati sintetici (sul telefono, come la apre
  // l'artigiano); le miniature caricate subito.
  'pagina-artigiano': async (page, {base}) => {
    await vai(page, base, LINK_ARTIGIANO_SINTETICO);
    await page.locator('#artisan-status').waitFor();
    if (await page.locator('#artisan-photos ul img').count()) {
      await page.evaluate(() => document.querySelectorAll('#artisan-photos ul img').forEach(i => { i.loading = 'eager'; }));
      await immaginiCaricate(page, '#artisan-photos ul img');
    }
  },
  // La consegna del manuale in raccolta, sul telefono: due buste, «👁 Anteprima», «📤 Condividi» e le due conferme (non si
  // premono). La prepara qui (cambia i dati: due buste e una consegna, una volta); apertura spostata sul giorno fisso.
  'consegna-raccolta': async (page, {base}) => {
    const percorso = await preparaConsegna(page, base);
    await vai(page, base, percorso);
    await page.locator('#handover-confirm').waitFor();
    await fissaGiorni(page, 'main');
  },
  // «📋 Storico consegne» con la consegna del manuale in raccolta e quella dei dati sintetici del 06/01/2026, in corso.
  'storico-consegne': async (page, {base}) => {
    await preparaConsegna(page, base);
    await vai(page, base, '/handovers/history');
    await page.locator('#handover-history-list li').first().waitFor();
    await fissaGiorni(page, '#handover-history-list');
  },
  // Sul Go dei backup (SUL_GO_BACKUP, slice 197): il riquadro «Rimaste aperte dai giorni scorsi» di «📤 Consegna ad
  // artigiano», con la consegna aperta il 12/03/2026 alle 15:04 e due buste che banco manuale ha preparato con le funzioni
  // del programma (gomanuale.go). «Riprendi» e «Svuota» non si premono. La data è fissa: niente da spostare.
  'consegne-rimaste-aperte': async (page, {base}) => {
    await vai(page, base, '/handovers');
    await page.locator('#handovers-open-past li').first().waitFor();
  },
  // --- capitolo 07, i messaggi (slice 194) ---
  // Impostazioni → «Messaggi WhatsApp», il riquadro «Pronta — con link» così com'è.
  'testi-pronta': async (page, {base}) => {
    await vai(page, base, '/settings/templates');
    await page.locator('#template-section-wa_pronta').waitFor();
  },
  // Sul Go con l'indirizzo pubblico: la busta del manuale portata in «Preventivo» (una volta) e il riquadro dell'avviso
  // WhatsApp aperto come pagina (/repairs/<id>/avviso), con il testo del preventivo. Non si preme «Invia».
  'avviso-preventivo': async (page, {base}) => {
    const id = await preparaPreventivoCliente(page, base);
    await vai(page, base, `/repairs/${id}/avviso`);
    await page.locator('#notice-body').waitFor();
  },
  // La pagina del cliente della busta del manuale (dal token vero, mai nella foto): testata, stato e «📲 Vuoi essere
  // avvisato in tempo reale?» (Telegram acceso su questo Go).
  'pagina-cliente': async (page, {base}) => {
    await preparaPreventivoCliente(page, base);
    await vai(page, base, `/r/${tokenCliente}`);
    await page.locator('#public-telegram').waitFor();
  },
  // La stessa pagina, il riquadro «Approva il preventivo» con i due pulsanti (non si premono).
  'pagina-cliente-preventivo': async (page, {base}) => {
    await preparaPreventivoCliente(page, base);
    await vai(page, base, `/r/${tokenCliente}`);
    await page.locator('#public-quote-approve').waitFor();
  },
  // Impostazioni → «Provider», riquadro «Telegram» del Go con Telegram acceso (bot e chat del banco, token mai mostrato).
  'provider-telegram': async (page, {base}) => {
    await vai(page, base, '/settings/providers');
    await page.locator('#telegram-bot-username').waitFor();
    await fissaGiorni(page, '#telegram-card');
  },
  // Impostazioni → «Promemoria», il modulo (senza lo storico, che dipende dal giorno del giro), sul Go con Telegram dove
  // ritardi e solleciti sono accesi.
  'promemoria-pagina': async (page, {base}) => {
    await vai(page, base, '/settings/promemoria');
    await page.locator('#jobs-form').waitFor();
    await fissaGiorni(page, '#jobs-form');
  },
  // «Termina tutte le sessioni» con la domanda accettata: la pagina di accesso con «Sessioni terminate…». Chiude tutte le
  // sessioni del Go del confronto: per ultima.
  'sessioni-terminate': async (page, {base}) => {
    await vai(page, base, '/settings/shop');
    page.once('dialog', d => d.accept());
    await Promise.all([page.waitForURL(u => u.pathname === '/login'), page.locator('#terminate-sessions').click()]);
    await page.locator('.flash-info', {hasText: 'Sessioni terminate.'}).waitFor();
  },
};

// Le ricette che vogliono la fotocamera finta: girano in un Chromium a parte, con due fotocamere
// finte (il disegno di Chromium, senza QR) e il permesso già dato. Il Chromium normale non ha
// nessuna fotocamera (la ricetta senza-fotocamera).
const CON_FOTOCAMERE = new Set(['fotocamera']);

// Le ricette che girano sul Go con l'indirizzo pubblico ($GO_TELEGRAM_URL), con il loro accesso: le vendite del
// capitolo 13 (senza indirizzo_pubblico il Go non emette, D-145), l'invito del capitolo 14, il link del cliente del
// capitolo 01 e i messaggi del capitolo 07 (link del cliente e Telegram acceso, slice 194).
const SUL_GO_CON_INDIRIZZO = new Set(['vendita-bozza', 'vendita-foto', 'vendita-foto-modulo', 'vendita-emessa',
  'vendita-scheda-emessa', 'vendita-chiusa', 'vendite-registro', 'vendite-cestino',
  'garanzia-valida', 'garanzia-sostituita', 'garanzia-terminata', 'garanzia-chiusa', 'garanzia-rifiuto',
  'vendita-correzione', 'vendita-revoca',
  'utenti-invito', 'invito-pagina',
  'nuova-salvata', 'avviso-preventivo', 'pagina-cliente', 'pagina-cliente-preventivo', 'provider-telegram', 'promemoria-pagina']);

// Le ricette dei due Go delle schermate dei capitoli 11 e 12 (slice 196, tools/banco/gomanuale.go), accesi da banco
// manuale solo per questo giro: il Go dei backup ($GO_BACKUP_URL: la chiavetta configurata che manca, la busta nel cestino
// da 45 giorni, l'avviso della conservazione) e la copia isolata ($GO_ISOLATA_URL: un ripristino vero).
// Dalla slice 197 anche: sul Go dei backup la consegna rimasta aperta (capitolo 08), la password dimenticata e l'account
// disattivato (capitolo 14); sulla copia isolata la vendita nel cestino da 45 giorni (capitolo 13).
// Dalla slice 218b, sul Go dei backup, anche le figure del capitolo 15: giornale risolto a mano, ritorno automatico,
// prenotazione decaduta e «Adesso non c'è un aggiornamento da disfare.».
const SUL_GO_BACKUP = new Set(['backup-riquadro', 'cestino-scaduta', 'registro-conservazione',
  'consegne-rimaste-aperte', 'reset-nuova', 'reset-inviata', 'utenti-disattivati',
  'aggiornamenti-giornale-risolto', 'aggiornamenti-ritorno-automatico', 'aggiornamenti-decaduta', 'torna-indietro-niente']);
const SUL_GO_ISOLATO = new Set(['copia-isolata', 'ripristino-conferma', 'vendita-cestino-scaduta']);

// etichettaDellaRiga controlla che la riga n delle righe in alto di «Aggiornamenti» sia quella attesa: il ritaglio la
// prende per posizione (#settings-panel > dl.backup-dati > dt:nth-of-type(n), schermate.json), e una riga in più nella pagina
// sposterebbe la figura su un'altra riga.
async function etichettaDellaRiga(page, n, attesa) {
  const t = (await page.locator(`#settings-panel > dl.backup-dati > dt:nth-of-type(${n})`).textContent()).trim();
  if (t !== attesa) throw new Error(`riga ${n} di «Aggiornamenti»: «${t}», attesa «${attesa}»`);
}

// --- giro -----------------------------------------------------------------------------------

// AMBIENTE_ITALIANO è l'ambiente del Chromium delle schermate: quello del container con la lingua italiana.
const AMBIENTE_ITALIANO = {...process.env, LANGUAGE: 'it_IT:it', LC_ALL: 'it_IT.UTF-8', LANG: 'it_IT.UTF-8'};

async function main() {
  const goConfronto = origine(process.env.GO_URL);
  const goConIndirizzo = origine(process.env.GO_TELEGRAM_URL);
  const goBackup = origine(process.env.GO_BACKUP_URL);
  const goIsolato = origine(process.env.GO_ISOLATA_URL);
  const elenco = JSON.parse(await readFile(process.env.SCHERMATE, 'utf8')).schermate;
  for (const s of elenco) if (!RICETTE[s.ricetta]) throw new Error(`ricetta sconosciuta: ${s.ricetta}`);
  const cred = {email: await filePrivato('/banco/cred/email'), password: await filePrivato('/banco/cred/password')};
  // I controlli del browser (il campo file, le date) in italiano, come sul telefono del negozio. Su Linux Chromium non
  // guarda --lang né il locale del contesto per i campi data, ora e file: prende la lingua dall'ambiente (LANGUAGE,
  // LC_ALL, LANG), e senza esce in americano (12/13/2026). Slice 197.
  const browser = await chromium.launch({headless: true, chromiumSandbox: true, args: ['--lang=it-IT'], env: AMBIENTE_ITALIANO});
  let browserCamere = null;
  let errori = 0;
  try {
    for (const s of elenco) {
      const camere = CON_FOTOCAMERE.has(s.ricetta);
      if (camere && !browserCamere) {
        browserCamere = await chromium.launch({headless: true, chromiumSandbox: true, env: AMBIENTE_ITALIANO, args: ['--lang=it-IT',
          '--use-fake-device-for-media-stream=device-count=2', '--use-fake-ui-for-media-stream']});
      }
      const base = SUL_GO_CON_INDIRIZZO.has(s.ricetta) ? goConIndirizzo : SUL_GO_BACKUP.has(s.ricetta) ? goBackup
        : SUL_GO_ISOLATO.has(s.ricetta) ? goIsolato : goConfronto;
      const {ctx, page} = await contesto(camere ? browserCamere : browser, base, s.vista, cred);
      if (camere) await ctx.grantPermissions(['camera'], {origin: base});
      try {
        await RICETTE[s.ricetta](page, {base, busta: s.busta, vista: s.vista});
        // Il cursore del campo attivo e le animazioni non devono cambiare la foto.
        await page.evaluate(() => document.activeElement && document.activeElement.blur && document.activeElement.blur());
        const opz = {animations: 'disabled', caret: 'hide', path: `${process.env.USCITA}/${s.file}`};
        if (s.elemento) await page.screenshot({...opz, fullPage: true, clip: await ritaglio(page, s.elemento)});
        else await page.screenshot(opz);
        console.log('fatta', s.file);
      } catch (e) {
        errori++;
        console.log('ERRORE', s.file, `(${s.ricetta})`, e && e.name, String(e && e.message || e).split('\n')[0].replace(/https:\/\/[^\s/]+/g, '<app>')
          .replace(/\/w\/[A-Za-z0-9_-]{43}/g, '/w/<token>').replace(/\/r\/[A-Za-z0-9_-]+/g, '/r/<token>').replace(/\/(invito|reset)\/[A-Za-z0-9_-]+/g, '/$1/<token>'));
      } finally {
        await ctx.close().catch(() => {});
      }
    }
  } finally {
    await browser.close().catch(() => {});
    if (browserCamere) await browserCamere.close().catch(() => {});
  }
  if (errori > 0) process.exit(1);
}

main().catch(e => { console.error('manuale:', e && e.name, String(e && e.message || e).split('\n')[0]); process.exit(1); });
