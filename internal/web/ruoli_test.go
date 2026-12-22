package web

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/clock"
)

// rigaPermesso è una riga di tabellaPermessi.
type rigaPermesso struct {
	standalone string // rotta o evento dello standalone
	goRotta    string // pattern del mux Go, "" se non c'è ancora
	chi        permesso
	voce       string
	rifiuto    string // per le azioni dentro una pagina comune: il messaggio dello standalone
}

// tabellaPermessi è la tabella dei permessi dello standalone a go-baseline = d3bab62 (ACC-05):
// router.ex (pipeline :require_owner_user, live_session :owner), user_auth.ex e gli eventi delle
// pagine comuni che chiedono Accounts.owner?/1. Ogni rotta della faccia interna del Go deve stare
// qui con lo stesso permesso (TestOgniRottaHaIlSuoPermesso); goRotta è vuota finché la funzione
// non c'è nel Go. Quando una slice porta una di queste funzioni, scrive qui la sua rotta e il test
// forgiato del dipendente.
//
// Le rotte del titolare rispondono al dipendente con un 302 a / e «Operazione riservata al
// titolare.» (require_owner/2, on_mount :ensure_owner). Le azioni dentro una pagina comune hanno
// invece il loro messaggio (rifiuto), sulla stessa pagina, senza scrivere niente: la slice che ne
// porta una le dà un permesso apposta, mai personale (TestUnaVoceUnPermesso).
var tabellaPermessi = []rigaPermesso{
	{"GET /healthz", "GET /healthz", aperta, "ADM-20", ""},
	{"GET /login", "GET /login", aperta, "ACC-01", ""},
	{"POST /login", "POST /login", aperta, "ACC-01", ""},
	{"DELETE /logout", "POST /logout", aperta, "ACC-03", ""},
	{"live / (WorkshopLive)", "GET /{$}", personale, "RIP-H-01", ""},
	{"live /nuova (WorkshopLive :new)", "GET /nuova", personale, "RIP-H-29", ""},
	// Il campo unico della home (slice 052, D-63): nello standalone la ricerca è il modulo GET della
	// lista e la scansione l'evento qr_lookup di WorkshopLive, per tutto il personale.
	{"modulo #repair-search-form (WorkshopLive)", "GET /cerca", personale, "RIP-H-03", ""},
	{"evento qr_lookup e qr_select (WorkshopLive)", "POST /cerca-qr", personale, "RIP-H-22", ""},
	// Il pannello delle azioni dopo la scansione (slice 054): gli eventi qr_advance, qr_confirm_yes e
	// qr_confirm_no, e qr_estimate di WorkshopLive, per tutto il personale.
	{"evento qr_advance e qr_confirm_yes (WorkshopLive)", "POST /repairs/{id}/qr-avanza", personale, "RIP-H-23", ""},
	{"evento qr_estimate (WorkshopLive)", "POST /repairs/{id}/qr-preventivo", personale, "RIP-H-25", ""},
	// Le azioni del riquadro della lista (slice 056): gli eventi quick-status, transition e toggle_pin di
	// WorkshopLive, per tutto il personale.
	{"evento quick-status (WorkshopLive)", "POST /repairs/{id}/rapido", personale, "RIP-H-14", ""},
	{"evento transition (WorkshopLive)", "POST /repairs/{id}/stato-lista", personale, "RIP-H-15", ""},
	{"evento toggle_pin (WorkshopLive)", "POST /repairs/{id}/pin", personale, "RIP-H-16", ""},
	{"evento save_repair (WorkshopLive :new)", "POST /nuova", personale, "RIP-H-30", ""},
	{"evento assist_extract (WorkshopLive :new, slice 108)", "POST /nuova/estrai", personale, "RIP-H-42", ""},
	{"upload :dictation (WorkshopLive :new, slice 109)", "POST /nuova/trascrivi", personale, "RIP-H-44", ""},
	{"live /repairs/:id (RepairLive)", "GET /repairs/{id}", personale, "RIP-S-01", ""},
	{"evento save (RepairLive)", "POST /repairs/{id}/modifica", personale, "RIP-S-04", ""},
	{"evento clear-expected-on (RepairLive)", "POST /repairs/{id}/togli-data", personale, "RIP-S-06", ""},
	{"evento transition (RepairLive)", "POST /repairs/{id}/stato", personale, "RIP-S-13", ""},
	{"evento reopen (RepairLive)", "POST /repairs/{id}/riapri", personale, "RIP-S-14", ""},
	{"evento waiting (RepairLive)", "POST /repairs/{id}/attesa", personale, "RIP-S-15", ""},
	{"evento return-from-artisan (RepairLive)", "POST /repairs/{id}/rientro", personale, "RIP-S-16", ""},
	{"evento revoke-quote (RepairLive)", "POST /repairs/{id}/preventivo/revoca", personale, "CLI-09", ""},
	{"evento reply (RepairLive)", "POST /repairs/{id}/risposta", personale, "RIP-S-20", ""},
	// Il popup «📲 Avvisa cliente» (slice 066): gli eventi notice-open (RepairLive e WorkshopLive),
	// notice-send e reset-notice (RepairLive), per tutto il personale.
	{"evento notice-open (RepairLive, WorkshopLive)", "GET /repairs/{id}/avviso", personale, "CLI-29", ""},
	{"evento notice-send (RepairLive, WorkshopLive)", "POST /repairs/{id}/avviso", personale, "CLI-30", ""},
	{"evento reset-notice (RepairLive)", "POST /repairs/{id}/azzera-avviso", personale, "CLI-36", ""},
	{"eventi telegram-status-send e -cancel (RepairLive, WorkshopLive)", "POST /repairs/{id}/notifica-telegram", personale, "CLI-47", ""},
	// «Togli dalla lista» degli invii registrati (slice 067): l'evento discard-send di RepairLive, per
	// tutto il personale.
	{"evento discard-send (RepairLive)", "POST /repairs/{id}/togli-invio", personale, "CLI-37", ""},
	{"GET /repairs/:repair_id/photos/:id", "GET /repairs/{id}/photos/{foto}", personale, "RIP-S-33", ""},
	{"GET /repairs/:id/anteprima-cliente", "GET /repairs/{id}/anteprima-cliente", personale, "RIP-S-27", ""},
	// Le foto della scheda (slice 038): allow_upload :camera e :gallery con handle_photo_progress,
	// e gli eventi toggle-photo-visibility e remove-photo di RepairLive, per tutto il personale.
	{"allow_upload :camera e :gallery (RepairLive)", "POST /repairs/{id}/foto", personale, "RIP-S-29", ""},
	{"evento toggle-photo-visibility (RepairLive)", "POST /repairs/{id}/foto/{foto}/visibilita", personale, "RIP-S-31", ""},
	{"evento remove-photo (RepairLive)", "POST /repairs/{id}/foto/{foto}/elimina", personale, "RIP-S-32", ""},
	{"POST /repairs/:id/photos", "POST /repairs/{id}/photos", personale, "RIP-S-35", ""},
	// La firma di consegna (slice 047): tre porte per il personale, l'azzeramento dietro
	// :require_owner_user (router.ex:299): il dipendente va a / con «Operazione riservata al titolare.».
	{"GET /repairs/:repair_id/firma", "GET /repairs/{id}/firma", personale, "RIP-S-37", ""},
	{"POST /repairs/:repair_id/firma", "POST /repairs/{id}/firma", personale, "RIP-S-38", ""},
	{"GET /repairs/:repair_id/firma.png", "GET /repairs/{id}/firma.png", personale, "RIP-S-39", ""},
	{"POST /repairs/:repair_id/firma/reset", "POST /repairs/{id}/firma/reset", soloTitolare, "RIP-S-40", ""},
	{"GET /repairs/:id/receipt.pdf", "GET /repairs/{id}/receipt.pdf", personale, "RIP-S-42", ""},
	{"GET /repairs/:id/label.pdf", "GET /repairs/{id}/label.pdf", personale, "RIP-S-43", ""},
	{"GET /repairs/:id/scheda.pdf", "GET /repairs/{id}/scheda.pdf", personale, "RIP-S-45", ""},
	{"GET /repairs/report.pdf", "GET /repairs/report.pdf", personale, "RIP-S-46", ""},
	{"GET /labels", "GET /labels", personale, "RIP-S-47", ""},
	{"GET /labels.pdf", "GET /labels.pdf", personale, "RIP-S-48", ""},
	// Solo Go (D-22 e D-66, Stefano 04/11/2026): l'azzeramento del contatore, solo del titolare,
	// dentro la pagina comune delle etichette.
	{"nessuna rotta (D-22: azzeramento del contatore)", "POST /labels/azzera", soloTitolare, "D-22", msgSoloTitolareAzzera},
	// Solo Go (slice 046, D-08 e D-09, Stefano 04/11/2026): la stampa diretta. La scelta delle
	// stampanti è una pagina delle impostazioni, del titolare; la stampa è per tutto il personale.
	{"nessuna rotta (D-08, D-09: Impostazioni → Stampanti)", "GET /settings/stampanti", soloTitolare, "D-08", ""},
	{"nessuna rotta (D-08, D-09: salva le stampanti)", "POST /settings/stampanti", soloTitolare, "D-08", ""},
	{"nessuna rotta (D-08: la pagina intermedia della stampa)", "GET /labels/stampa", personale, "RIP-S-48", ""},
	{"nessuna rotta (D-08: «🖨 Stampa su <coda>»)", "POST /labels/stampa", personale, "RIP-S-48", ""},
	{"nessuna rotta (D-09: «🖨 Stampa etichetta»)", "POST /repairs/{id}/stampa-etichetta", personale, "RIP-S-43", ""},
	// L'anagrafica degli artigiani (slice 076): live /settings/anagrafiche e gli eventi create_artisan,
	// update_artisan e delete_artisan di OreficerieLive, per tutto il personale.
	{"live /settings/anagrafiche (OreficerieLive)", "GET /settings/anagrafiche", personale, "ART-01", ""},
	{"evento create_artisan (OreficerieLive)", "POST /settings/anagrafiche/artigiani", personale, "ART-02", ""},
	{"evento update_artisan (OreficerieLive)", "POST /settings/anagrafiche/artigiani/{id}", personale, "ART-03", ""},
	{"evento delete_artisan (OreficerieLive)", "POST /settings/anagrafiche/artigiani/{id}/elimina", personale, "ART-04", ""},
	// Le oreficerie clienti nella stessa pagina (slice 086): gli eventi create e update, per tutto il personale.
	// Un'eliminazione non c'è (ORE-03).
	{"evento create (OreficerieLive)", "POST /settings/anagrafiche/oreficerie", personale, "ORE-02", ""},
	{"evento update (OreficerieLive)", "POST /settings/anagrafiche/oreficerie/{id}", personale, "ORE-03", ""},
	// I lotti d'avviso alle oreficerie (slice 088): live /ready-lots (ReadyLotsLive, evento open), per tutto il
	// personale (nessuna regola di ruolo propria, dietro l'autenticazione).
	{"live /ready-lots (ReadyLotsLive)", "GET /ready-lots", personale, "ORE-04", ""},
	{"evento open (ReadyLotsLive)", "POST /ready-lots", personale, "ORE-05", ""},
	// La pagina di un lotto (slice 089): live /ready-lots/:id (ReadyLotLive, eventi add, add_scanned, add_candidate e
	// remove), per tutto il personale.
	{"live /ready-lots/:id (ReadyLotLive)", "GET /ready-lots/{id}", personale, "ORE-06", ""},
	{"evento add (ReadyLotLive)", "POST /ready-lots/{id}/aggiungi", personale, "ORE-06", ""},
	{"evento add_scanned (ReadyLotLive)", "POST /ready-lots/{id}/qr", personale, "ORE-06", ""},
	{"evento add_candidate (ReadyLotLive)", "POST /ready-lots/{id}/buste/{busta}/aggiungi", personale, "ORE-08", ""},
	{"evento remove (ReadyLotLive)", "POST /ready-lots/{id}/buste/{busta}/togli", personale, "ORE-09", ""},
	// Lo scanner continuo del lotto (slice 090): l'evento scan_continuous di ReadyLotLive, con la risposta in JSON.
	{"evento scan_continuous (ReadyLotLive)", "POST /ready-lots/{id}/scansione", personale, "ORE-07", ""},
	// «📤 Chiudi e invia» (slice 091): l'evento send di ReadyLotLive, per tutto il personale.
	{"evento send (ReadyLotLive)", "POST /ready-lots/{id}/invia", personale, "ORE-10", ""},
	{"ReadyLotHistoryLive :index", "GET /ready-lots/history", personale, "ORE-11", ""},
	{"ReadyLotHistoryLive :show", "GET /ready-lots/history/{id}", personale, "ORE-12", ""},
	{"evento prepare-resend (ReadyLotHistoryLive)", "POST /ready-lots/history/{id}/prepara", personale, "ORE-13", ""},
	{"evento open-resend (ReadyLotHistoryLive)", "POST /ready-lots/history/{id}/reinvia", personale, "ORE-13", ""},
	// Le consegne all'artigiano (slice 077): live /handovers (HandoverLive, evento open) e /handovers/:id
	// (HandoverSessionLive, eventi add, remove e confirm), per tutto il personale.
	{"live /handovers (HandoverLive)", "GET /handovers", personale, "ART-05", ""},
	{"evento open (HandoverLive)", "POST /handovers", personale, "ART-06", ""},
	{"live /handovers/:id (HandoverSessionLive)", "GET /handovers/{id}", personale, "ART-08", ""},
	{"evento add (HandoverSessionLive)", "POST /handovers/{id}/aggiungi", personale, "ART-08", ""},
	{"evento remove (HandoverSessionLive)", "POST /handovers/{id}/buste/{busta}/togli", personale, "ART-10", ""},
	{"evento confirm (HandoverSessionLive)", "POST /handovers/{id}/conferma", personale, "ART-11", ""},
	// Lo scanner continuo (slice 079): l'evento add_scanned di HandoverSessionLive, con la risposta in JSON.
	{"evento add_scanned (HandoverSessionLive)", "POST /handovers/{id}/scansione", personale, "ART-09", ""},
	// Solo Go (D-188, slice 195): «Riprendi» e «Svuota» delle consegne rimaste aperte dai giorni scorsi, per tutto il
	// personale come le altre azioni delle consegne.
	{"nessuna rotta (D-188: «Riprendi» di una consegna dei giorni scorsi)", "POST /handovers/{id}/riprendi", personale, "D-188", ""},
	{"nessuna rotta (D-188: «Svuota» di una consegna dei giorni scorsi)", "POST /handovers/{id}/svuota", personale, "D-188", ""},
	// Le stampe della consegna (slice 078): il PDF delle etichette (HandoverLabelController, senza controllo di
	// ruolo) e «🖨 Stampa e conferma», che senza stampante è l'evento confirm e con la stampante la D-09.
	{"GET /handovers/:id/labels.pdf", "GET /handovers/{id}/labels.pdf", personale, "ART-12", ""},
	{"evento confirm di «🖨 Stampa e conferma» (HandoverSessionLive; D-09)", "POST /handovers/{id}/stampa-conferma", personale, "ART-12", ""},
	// Aperte, ma l'azione vale solo per il titolare attivo con password (password_recovery.ex):
	// un dipendente non riceve mai il link. La regola sta nel dominio, non nella rotta.
	{"GET /reset-request", "GET /reset-request", aperta, "ACC-13", ""},
	{"POST /reset-request", "POST /reset-request", aperta, "ACC-13", ""},
	{"GET /reset/:token", "GET /reset/{token}", aperta, "ACC-14", ""},
	{"POST /reset/:token", "POST /reset/{token}", aperta, "ACC-14", ""},
	// Aperte: il token nel percorso è tutta l'autorizzazione (InvitationController).
	{"GET /invito/:token", "GET /invito/{token}", aperta, "ACC-09", ""},
	{"POST /invito/:token", "POST /invito/{token}", aperta, "ACC-09", ""},
	// Solo Go (ACC-16 sostituita: lo standalone crea il primo titolare dall'installer, senza
	// rotta). Aperte: il codice nel percorso è tutta l'autorizzazione, e vale solo con utenti vuota.
	{"nessuna rotta (GET; Bootstrap.admin_from_files/2)", "GET /configura/{codice}", aperta, "ACC-16", ""},
	{"nessuna rotta (POST; Bootstrap.admin_from_files/2)", "POST /configura/{codice}", aperta, "ACC-16", ""},
	// Aperte e senza sessione: il browser le chiede da solo (PwaController, BrandingController e
	// Plug.Static nello standalone, fuori da ogni pipeline). Logo e icone dalla slice 170 (marchio.go), sulle
	// due facce; gli asset hanno nel nome un pezzo dell'hash del contenuto.
	{"GET /manifest.webmanifest", "GET /manifest.webmanifest", aperta, "ADM-07", ""},
	{"GET /sw.js", "GET /sw.js", aperta, "ADM-07", ""},
	// Il logo in lettura è di ADM-05 (pubblico), ma la voce ha il caricamento del titolare (POST /settings/logo) e
	// TestUnaVoceUnPermesso vuole un permesso per voce: la riga sta con le icone, sotto ADM-07 (slice 170).
	{"GET /branding/logo.jpg", "GET /branding/logo.jpg", aperta, "ADM-07", ""},
	{"GET /branding/icon-192.png", "GET /branding/icon-192.png", aperta, "ADM-07", ""},
	{"GET /branding/icon-512.png", "GET /branding/icon-512.png", aperta, "ADM-07", ""},
	{"Plug.Static /assets e /settings-tabs.css", "GET /assets/{nome}", aperta, "ADM-22", ""},

	// Pagine del titolare (live_session :owner).
	{"live /audit", "GET /audit", soloTitolare, "ADM-16", ""},
	{"live /settings", "GET /settings", soloTitolare, "ADM-01", ""},
	{"live /settings/shop", "GET /settings/shop", soloTitolare, "ADM-02", ""},
	{"evento save (ShopLive)", "POST /settings/shop", soloTitolare, "ADM-02", ""},
	// La stima dei tempi (slice 102): l'evento save_estimate della stessa pagina, con la sua rotta solo del Go.
	{"evento save_estimate (ShopLive)", "POST /settings/shop/stima", soloTitolare, "ADM-04", ""},
	// L'operatività della home e la grandezza della galleria (slice 169): l'evento save_operator, con la sua rotta solo del Go.
	{"evento save_operator (ShopLive)", "POST /settings/shop/operativita", soloTitolare, "ADM-03", ""},
	// I colori della barra e la grandezza del logo (slice 172): l'evento save_appearance, con la sua rotta solo del Go.
	{"evento save_appearance (ShopLive)", "POST /settings/shop/aspetto", soloTitolare, "ADM-06", ""},
	// La pagina «Provider di invio», parte email (slice 069b): live /settings/providers e gli eventi
	// save_smtp e test di ProvidersLive, del titolare; solo Go l'interruttore dell'email (D-03) e le email
	// rimaste in coda da scartare o mandare una per una (D-27).
	{"live /settings/providers", "GET /settings/providers", soloTitolare, "ADM-09", ""},
	{"evento save_smtp (ProvidersLive)", "POST /settings/providers/smtp", soloTitolare, "CLI-52", ""},
	{"evento test, canale email (ProvidersLive)", "POST /settings/providers/prova", soloTitolare, "CLI-52", ""},
	{"nessuna rotta (D-03: accensione dell'email)", "POST /settings/providers/accensione", soloTitolare, "D-03", ""},
	{"nessuna rotta (D-27: scarta un'email rimasta in coda)", "POST /settings/providers/sospese/{id}/scarta", soloTitolare, "D-27", ""},
	{"nessuna rotta (D-27: manda un'email rimasta in coda)", "POST /settings/providers/sospese/{id}/manda", soloTitolare, "D-27", ""},
	// La parte Telegram (slice 071): gli eventi save_telegram, test di «telegram» e
	// toggle_customer_notifications di ProvidersLive, del titolare; solo Go l'interruttore dell'invio
	// Telegram (D-03). Scarta e manda dei messaggi Telegram rimasti in coda sono le due rotte sopra.
	{"evento save_telegram (ProvidersLive)", "POST /settings/providers/telegram", soloTitolare, "ADM-10", ""},
	{"evento test, canale telegram (ProvidersLive)", "POST /settings/providers/prova-telegram", soloTitolare, "ADM-10", ""},
	{"evento toggle_customer_notifications (ProvidersLive)", "POST /settings/providers/notifiche-clienti", soloTitolare, "ADM-10", ""},
	{"nessuna rotta (D-03: accensione di Telegram)", "POST /settings/providers/accensione-telegram", soloTitolare, "D-03", ""},
	// La pagina «Assistente e dettatura», parte configurazione (slice 107): live /settings/assistente e gli
	// eventi save_ai, save_stt e test di AssistLive, del titolare.
	{"live /settings/assistente", "GET /settings/assistente", soloTitolare, "ADM-11", ""},
	{"evento save_ai (AssistLive)", "POST /settings/assistente/estrazione", soloTitolare, "ADM-11", ""},
	{"evento save_stt (AssistLive)", "POST /settings/assistente/trascrizione", soloTitolare, "ADM-11", ""},
	{"evento test (AssistLive)", "POST /settings/assistente/prova", soloTitolare, "ADM-11", ""},
	{"nessuna rotta (D-221: conferma di un indirizzo remoto importato, slice 201e-2)", "POST /settings/assistente/conferma", soloTitolare, "D-221", ""},
	// La raccolta dei dettati della stessa pagina (slice 114): gli eventi training_on, training_off, training_refill,
	// training_exclude e training_exclude_customer di AssistLive, del titolare.
	{"evento training_on (AssistLive)", "POST /settings/assistente/raccolta/accendi", soloTitolare, "RIP-H-49", ""},
	{"evento training_off (AssistLive)", "POST /settings/assistente/raccolta/spegni", soloTitolare, "RIP-H-49", ""},
	{"evento training_refill (AssistLive)", "POST /settings/assistente/raccolta/lotto", soloTitolare, "RIP-H-49", ""},
	{"evento training_exclude (AssistLive)", "POST /settings/assistente/raccolta/escludi", soloTitolare, "RIP-H-50", ""},
	{"evento training_exclude_customer (AssistLive)", "POST /settings/assistente/raccolta/escludi-cliente", soloTitolare, "RIP-H-50", ""},
	// La pagina «Promemoria e job» (slice 098): live /settings/promemoria e gli eventi save e run di JobsLive.
	{"live /settings/promemoria", "GET /settings/promemoria", soloTitolare, "JOB-05", ""},
	{"evento save (JobsLive)", "POST /settings/promemoria", soloTitolare, "JOB-05", ""},
	{"evento run (JobsLive)", "POST /settings/promemoria/esegui", soloTitolare, "JOB-06", ""},
	// «Esegui adesso» del backup (slice 124, D-115): solo Go, lo standalone fa il backup fuori dal pacchetto.
	{"nessuna rotta (D-115: «Esegui adesso» del backup)", "POST /settings/backup/esegui", soloTitolare, "OPS-28", ""},
	{"nessuna rotta (D-115: ora del backup notturno, slice 133b)", "POST /settings/backup/ora", soloTitolare, "OPS-28", ""},
	// La pagina Impostazioni → Backup (slice 126, tema E): solo Go, del titolare, sola lettura.
	{"nessuna rotta (OPS-28: pagina Impostazioni → Backup)", "GET /settings/backup", soloTitolare, "OPS-28", ""},
	// La copia remota nella pagina Backup (slice 129, OPS-16): solo Go, lo standalone copia fuori sede con restic.
	{"nessuna rotta (OPS-16: chiave dell'apparecchio per la copia remota)", "POST /settings/backup/chiave-sftp", soloTitolare, "OPS-16", ""},
	{"nessuna rotta (OPS-16: impronta del server della copia remota)", "POST /settings/backup/remoto/impronta", soloTitolare, "OPS-16", ""},
	{"nessuna rotta (OPS-16: configurazione della copia remota)", "POST /settings/backup/remoto", soloTitolare, "OPS-16", ""},
	{"nessuna rotta (OPS-16: prova della copia remota)", "POST /settings/backup/remoto/prova", soloTitolare, "OPS-16", ""},
	{"nessuna rotta (OPS-16: spegnimento della copia remota)", "POST /settings/backup/remoto/togli", soloTitolare, "OPS-16", ""},
	// La conferma del ripristino (slice 131, D-12, D-118): solo Go, lo standalone rifà il ripristino con --live.
	{"nessuna rotta (OPS-19: pagina della conferma del ripristino)", "GET /settings/backup/ripristino", soloTitolare, "OPS-19", ""},
	{"nessuna rotta (OPS-19: conferma del ripristino)", "POST /settings/backup/ripristino", soloTitolare, "OPS-19", ""},
	// La pagina «Torna alla versione di prima» (slice 215a, D-228): solo Go, del titolare, sola lettura.
	// La pagina «Aggiornamenti» (slice 216b, D-226): solo Go, del titolare, sola lettura.
	{"nessuna rotta (OPS-20: pagina «Aggiornamenti»)", "GET /settings/aggiornamenti", soloTitolare, "OPS-20", ""},
	{"nessuna rotta (OPS-20: pagina «Torna alla versione di prima»)", "GET /settings/aggiornamenti/torna-indietro", soloTitolare, "OPS-20", ""},
	{"nessuna rotta (D-229: «Aggiorna stanotte», slice 213b)", "POST /settings/aggiornamenti/stanotte", soloTitolare, "OPS-20", ""},
	{"nessuna rotta (D-229: annullamento della prenotazione, slice 213b)", "POST /settings/aggiornamenti/stanotte/annulla", soloTitolare, "OPS-20", ""},
	{"nessuna rotta (D-231: «Torna indietro stanotte», slice 215b)", "POST /settings/aggiornamenti/torna-indietro/stanotte", soloTitolare, "OPS-20", ""},
	{"nessuna rotta (D-231: annullamento del ritorno prenotato, slice 215b)", "POST /settings/aggiornamenti/torna-indietro/stanotte/annulla", soloTitolare, "OPS-20", ""},
	{"live /settings/templates", "GET /settings/templates", soloTitolare, "ADM-13", ""},
	{"evento save (TemplatesLive)", "POST /settings/templates", soloTitolare, "CLI-38", ""},
	{"evento restore (TemplatesLive)", "POST /settings/templates/ripristina", soloTitolare, "CLI-38", ""},
	{"live /settings/utenti", "GET /settings/utenti", soloTitolare, "ACC-06", ""},
	{"evento deactivate (UsersLive)", "POST /settings/utenti/{id}/disattiva", soloTitolare, "ACC-10", ""},
	{"evento set_role (UsersLive)", "POST /settings/utenti/{id}/ruolo", soloTitolare, "ACC-11", ""},
	{"evento invite (UsersLive)", "POST /settings/utenti/invita", soloTitolare, "ACC-07", ""},
	{"evento reissue (UsersLive)", "POST /settings/utenti/{id}/nuovo-link", soloTitolare, "ACC-08", ""},
	// La durata del cestino (slice 138): live /settings/cestino e l'evento save di TrashConfigLive.
	{"live /settings/cestino", "GET /settings/cestino", soloTitolare, "RIP-S-54", ""},
	{"evento save (TrashConfigLive)", "POST /settings/cestino", soloTitolare, "ADM-14", ""},
	// La conservazione delle foto (slice 141): live /settings/retention-foto e l'evento save di PhotoRetentionLive.
	{"live /settings/retention-foto", "GET /settings/retention-foto", soloTitolare, "ADM-15", ""},
	{"evento save (PhotoRetentionLive)", "POST /settings/retention-foto", soloTitolare, "RIP-S-56", ""},
	// Rotte del titolare (pipeline :require_owner_user).
	{"GET /audit/export.csv", "", soloTitolare, "ADM-18", ""},
	{"GET /export.zip", "", soloTitolare, "ADM-19", ""},
	{"POST /settings/sessions/terminate-all", "POST /settings/sessions/terminate-all", soloTitolare, "ACC-12", ""}, // slice 173
	{"POST /settings/logo", "POST /settings/logo", soloTitolare, "ADM-05", ""},                                     // slice 171 (logo.go)
	// Lo storico delle consegne (slice 082): il dettaglio è /handovers/{storico}/{id} (storico.go: il mux di Go non
	// prende /handovers/history/{id} accanto a /handovers/{id}/labels.pdf).
	{"live /handovers/history (HandoverHistoryLive :index)", "GET /handovers/history", personale, "ART-15", ""},
	{"live /handovers/history/:id (HandoverHistoryLive :show)", "GET /handovers/{storico}/{id}", personale, "ART-16", ""},
	{"POST /handovers/history/:id/delete", "POST /handovers/history/{id}/delete", soloTitolare, "ART-17", ""},
	{"POST /handovers/history/:id/detach", "POST /handovers/history/{id}/detach", soloTitolare, "ART-18", ""},
	// I solleciti (slice 083): nessuna regola di ruolo, come ArtisanRemindersLive.
	{"live /handovers/reminders (ArtisanRemindersLive)", "GET /handovers/reminders", personale, "ART-20", ""},
	{"evento record-reminder (ArtisanRemindersLive)", "POST /handovers/reminders", personale, "ART-21", ""},

	// Azioni del titolare dentro pagine comuni.
	{"evento revoke-link (RepairLive)", "POST /repairs/{id}/revoca-link", soloTitolare, "CLI-24", "Solo il titolare può revocare il link."},
	{"evento regenerate-link (RepairLive)", "POST /repairs/{id}/nuovo-link", soloTitolare, "CLI-25", "Solo il titolare può generare un nuovo link."},
	// Solo Go (slice 198): «Revoca il link» dell'artigiano (D-190) e «Spegni il link» del lotto (D-189), del titolare.
	{"nessuna rotta (D-190: «Revoca il link» dell'artigiano)", "POST /repairs/{id}/revoca-link-artigiano", soloTitolare, "D-190", "Solo il titolare può revocare il link dell'artigiano."},
	{"nessuna rotta (D-189: «Spegni il link» del lotto)", "POST /ready-lots/{id}/spegni-link", soloTitolare, "D-189", "Solo il titolare può spegnere il link del lotto."},
	{"nessuna rotta (D-189: «Spegni il link» dallo storico)", "POST /ready-lots/history/{id}/spegni-link", soloTitolare, "D-189", "Solo il titolare può spegnere il link del lotto."},
	{"evento training-exclude-customer (RepairLive)", "POST /repairs/{id}/escludi-raccolta", soloTitolare, "RIP-S-26", "Solo il titolare può escludere un cliente."},
	{"evento trash (RepairLive)", "POST /repairs/{id}/cestino", personale, "RIP-S-49", ""},
	// Il registro di emergenza in lettura (slice 180): live /emergenza e /emergenza/:id (EmergencyLive :index e :show) nella
	// live_session :authenticated, per tutto il personale.
	{"live /emergenza (EmergencyLive :index)", "GET /emergenza", personale, "EME-01", ""},
	{"live /emergenza/:id (EmergencyLive :show)", "GET /emergenza/{id}", personale, "EME-04", ""},
	// Apertura e chiusura (slice 181): gli eventi open (tutto il personale) e close (Accounts.owner?/1) dell'indice.
	{"evento open (EmergencyLive)", "POST /emergenza/apri", personale, "EME-02", ""},
	{"evento close (EmergencyLive)", "POST /emergenza/{id}/chiudi", soloTitolare, "EME-14", "Solo il titolare può chiudere l'evento d'emergenza."},
	// La riga libera (slice 182): l'evento save del modulo «➕ Aggiungi riga», per tutto il personale.
	{"evento save (EmergencyLive)", "POST /emergenza/{id}/righe", personale, "EME-05", ""},
	// La busta nel registro (slice 183): gli eventi scan e pick di EmergencyLive, per tutto il personale come il resto
	// della riga.
	{"evento scan (EmergencyLive)", "POST /emergenza/{id}/qr", personale, "EME-08", ""},
	{"evento pick (EmergencyLive)", "POST /emergenza/{id}/scegli", personale, "EME-09", ""},
	{"evento reverse (EmergencyLive)", "", soloTitolare, "EME-12", "Solo il titolare può stornare una riga."},
	{"evento delete (EmergencyLive)", "", soloTitolare, "EME-13", "Solo il titolare può eliminare una riga."},
	// I documenti del registro (slice 185–188): get "/emergenza/:event_id/…" (EmergencyDocumentController) nello scope con
	// :browser e :require_authenticated_user, fuori da :emergency_banner, per tutto il personale. Il CSV dalla 185, la
	// ricevuta dalla 186, il riepilogo dalla 187, il pacchetto dalla 188.
	{"get /emergenza/:event_id/riga/:id/ricevuta.pdf (EmergencyDocumentController :receipt)", "GET /emergenza/{evento}/riga/{id}/ricevuta.pdf", personale, "EME-15", ""},
	{"get /emergenza/:event_id/cumulativo.pdf (EmergencyDocumentController :summary)", "GET /emergenza/{evento}/cumulativo.pdf", personale, "EME-16", ""},
	{"get /emergenza/:event_id/pacchetto.pdf (EmergencyDocumentController :package)", "GET /emergenza/{evento}/pacchetto.pdf", personale, "EME-17", ""},
	{"get /emergenza/:event_id/export.csv (EmergencyDocumentController :csv)", "GET /emergenza/{evento}/export.csv", personale, "EME-18", ""},
	// Il registro delle vendite (slice 148): live /sales (SalesLive :index) nella live_session :authenticated, per tutto il
	// personale; il modulo dei filtri (l'evento filter) è un GET che porta all'indirizzo del registro. La scheda (slice
	// 149): live /sales/:id (SalesLive :show), nella stessa live_session.
	{"live /sales (SalesLive :index)", "GET /sales", personale, "VEN-01", ""},
	{"evento filter (SalesLive)", "GET /sales/filtra", personale, "VEN-02", ""},
	{"live /sales/:id (SalesLive :show)", "GET /sales/{id}", personale, "VEN-03", ""},
	// La bozza (slice 150): live /sales/nuova (SalesLive :new) nella stessa live_session; l'evento save di una vendita nuova
	// e di una bozza per tutto il personale; delete di una bozza solo del titolare (Accounts.owner?/1).
	{"live /sales/nuova (SalesLive :new)", "GET /sales/nuova", personale, "VEN-04", ""},
	{"evento save di una vendita nuova (SalesLive)", "POST /sales/nuova", personale, "VEN-04", ""},
	{"evento save di una bozza (SalesLive)", "POST /sales/{id}/modifica", personale, "VEN-06", ""},
	{"evento save di una vendita emessa (SalesLive, revisione)", "POST /sales/{id}/correggi", soloTitolare, "VEN-14", "Operazione riservata al titolare."},
	{"evento trash (SalesLive)", "POST /sales/{id}/cestino", soloTitolare, "VEN-18", "Operazione riservata al titolare."},
	{"evento delete di una bozza (SalesLive)", "POST /sales/{id}/elimina", soloTitolare, "VEN-07", "Operazione riservata al titolare."},
	{"evento reopen (SalesLive)", "POST /sales/{id}/riapri", soloTitolare, "VEN-17", "Operazione riservata al titolare."},
	{"evento revoke (SalesLive, revisione)", "POST /sales/{id}/revoca", soloTitolare, "VEN-26", "Operazione riservata al titolare."},
	// La chiusura (slice 154): l'evento close per tutto il personale; rimborso e annullamento li ferma il gestore della stessa
	// rotta (closure[operation], azioniDelTitolareDentro), con il messaggio di owner_denied/1.
	{"evento close (SalesLive)", "POST /sales/{id}/chiudi", personale, "VEN-16", ""},
	{"evento close con rimborso o annullamento (SalesLive)", "", soloTitolare, "VEN-16", "Operazione riservata al titolare."},
	// Le foto (slice 151): save-photo e remove-photo di SalesLive per tutto il personale (nessun owner?/1); la rotta dei
	// byte get "/sales/:id/photos/:position" nello scope :browser con :require_authenticated_user.
	{"evento save-photo (SalesLive)", "POST /sales/{id}/foto", personale, "VEN-08", ""},
	{"evento remove-photo (SalesLive)", "POST /sales/{id}/foto/{posizione}/rimuovi", personale, "VEN-09", ""},
	{"get /sales/:id/photos/:position (SalePhotoController)", "GET /sales/{id}/photos/{posizione}", personale, "VEN-10", ""},
	// L'emissione (slice 152): l'evento issue per tutto il personale.
	{"evento issue (SalesLive)", "POST /sales/{id}/emetti", personale, "VEN-11", ""},
	// Il documento di cortesia (slice 157): post "/sales/:id/document.pdf" (SaleDocumentController.create/2) nello scope
	// :browser con :require_authenticated_user, per tutto il personale.
	{"post /sales/:id/document.pdf (SaleDocumentController)", "POST /sales/{id}/document.pdf", personale, "VEN-19", ""},
	{"live /cestino (TrashLive)", "GET /cestino", personale, "RIP-S-51", ""},
	{"evento restore di una busta (TrashLive)", "POST /cestino/repair/{id}/ripristina", personale, "RIP-S-52", ""},
	{"evento purge di una busta (TrashLive, Accounts.owner?)", "POST /cestino/repair/{id}/elimina", soloTitolare, "RIP-S-53", ""},
	{"evento restore di una vendita (TrashLive)", "POST /cestino/sale/{id}/ripristina", soloTitolare, "VEN-18", ""},
	{"evento purge di una vendita (TrashLive, Accounts.owner?)", "POST /cestino/sale/{id}/elimina", soloTitolare, "VEN-18", ""},
	{"evento purge (TrashLive)", "", soloTitolare, "RIP-S-53", ""},
}

// inventario: ACC-05, VEN-33
// Ogni rotta della faccia interna sta nella tabella dei permessi dello standalone con lo stesso
// permesso, e ogni riga della tabella che nomina una rotta Go la trova registrata.
func TestOgniRottaHaIlSuoPermesso(t *testing.T) {
	_, f, err := costruisciInterna(dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, &utentiFinti{attivo: true}), nil)
	if err != nil {
		t.Fatal(err)
	}
	inTabella := map[string]permesso{}
	for _, r := range tabellaPermessi {
		if r.goRotta != "" {
			if _, doppia := inTabella[r.goRotta]; doppia {
				t.Errorf("rotta %q due volte nella tabella", r.goRotta)
			}
			inTabella[r.goRotta] = r.chi
		}
		if (r.rifiuto != "") && r.chi != soloTitolare {
			t.Errorf("%s: un messaggio di rifiuto su un'azione non del titolare", r.standalone)
		}
	}
	registrate := map[string]bool{}
	for _, r := range f.rotte {
		registrate[r.pattern] = true
		chi, ok := inTabella[r.pattern]
		if !ok {
			t.Errorf("rotta %q senza permesso nella tabella dello standalone", r.pattern)
		} else if chi != r.chi {
			t.Errorf("rotta %q: permesso %v, la tabella dice %v", r.pattern, r.chi, chi)
		}
	}
	for p := range inTabella {
		if !registrate[p] {
			t.Errorf("la tabella nomina %q, che la faccia interna non registra", p)
		}
	}
}

// azioniDelTitolareDentro (D-152, coordinatore, 04/12/2026) sono le azioni del titolare che lo standalone decide dentro un evento di tutti, con un campo del
// modulo (non con un evento suo): nel Go stanno nella rotta di tutti indicata, che le ferma per il dipendente con il
// messaggio della riga. Sono le sole righe del titolare che possono restare senza rotta e condividere la voce con una riga
// di tutti; il comportamento lo prova il test della rotta (TestChiusuraDelDipendente per la chiusura, slice 154).
var azioniDelTitolareDentro = map[string]string{
	"evento close con rimborso o annullamento (SalesLive)": "POST /sales/{id}/chiudi",
}

// rigaDelleVendite dice se una riga della tabella è delle vendite: la voce VEN-…, o il nome dello standalone di una pagina
// o di un controller delle vendite (SalesLive, SalePhotoController, SaleDocumentController), o un evento di TrashLive su
// una vendita; così una riga di SalesLive scritta con un'altra voce non sfugge.
func rigaDelleVendite(r rigaPermesso) bool {
	return strings.HasPrefix(r.voce, "VEN-") || strings.Contains(r.standalone, "SalesLive") ||
		strings.Contains(r.standalone, "SalePhotoController") || strings.Contains(r.standalone, "SaleDocumentController") ||
		(strings.Contains(r.standalone, "TrashLive") && strings.Contains(r.standalone, "vendita"))
}

// venditeSenzaRotta sono le righe delle vendite (rigaDelleVendite) della tabella senza una rotta Go, tolte le azioni di
// azioniDelTitolareDentro (D-152), che una rotta di tutti fa già.
func venditeSenzaRotta(tabella []rigaPermesso) []string {
	var senza []string
	for _, r := range tabella {
		if !rigaDelleVendite(r) || r.goRotta != "" {
			continue
		}
		if _, dentro := azioniDelTitolareDentro[r.standalone]; dentro {
			continue
		}
		senza = append(senza, r.standalone)
	}
	return senza
}

// inventario: VEN-33
// Con la T4.12 finita (slice 160) nessuna riga delle vendite resta senza rotta: ogni evento di SalesLive e di TrashLive
// sulle vendite dello standalone a go-baseline (filter, new, save, issue, trash, delete, reopen, revoke, close,
// save-photo, remove-photo, restore e purge di una vendita) ha la sua rotta con il suo permesso, che
// TestOgniRottaHaIlSuoPermesso e TestDipendenteForzaLeRotteDelTitolare provano. L'unica eccezione è la chiusura con
// rimborso o annullamento (azioniDelTitolareDentro, D-152), che il gestore di POST /sales/{id}/chiudi ferma per il
// dipendente (TestChiusuraDelDipendente). Le rotte pubbliche delle vendite (/w/, /g/) sono della T4.13. Una riga finta
// senza rotta si vede.
func TestVenditeNessunaRigaSenzaRotta(t *testing.T) {
	if senza := venditeSenzaRotta(tabellaPermessi); len(senza) != 0 {
		t.Errorf("righe delle vendite senza rotta: %q", senza)
	}
	// Righe finte senza rotta: una con la voce VEN-, una di SalesLive con un'altra voce, una di TrashLive su una vendita;
	// l'evento generico di TrashLive su una busta non è delle vendite.
	finte := []rigaPermesso{
		{"evento finto (SalesLive)", "", soloTitolare, "VEN-99", "Operazione riservata al titolare."},
		{"evento finto due (SalesLive)", "", soloTitolare, "ACC-05", "Operazione riservata al titolare."},
		{"evento finto di una vendita (TrashLive)", "", soloTitolare, "RIP-S-53", ""},
		{"evento finto di una busta (TrashLive)", "", soloTitolare, "RIP-S-53", ""},
	}
	finta := append(slices.Clone(tabellaPermessi), finte...)
	if senza := venditeSenzaRotta(finta); !slices.Equal(senza, []string{"evento finto (SalesLive)", "evento finto due (SalesLive)",
		"evento finto di una vendita (TrashLive)"}) {
		t.Errorf("righe finte senza rotta: %q", senza)
	}
	// L'eccezione c'è davvero nella tabella, senza rotta e con il messaggio.
	for nome := range azioniDelTitolareDentro {
		if !slices.ContainsFunc(tabellaPermessi, func(r rigaPermesso) bool {
			return r.standalone == nome && strings.HasPrefix(r.voce, "VEN-") && r.goRotta == "" && r.rifiuto != ""
		}) {
			t.Errorf("eccezione %q non nella tabella delle vendite", nome)
		}
	}
}

// inventario: ACC-05
// Una voce con un'azione del titolare non può avere una rotta Go di tutti: chi porta CLI-24
// registrando la revoca come personale (con una riga nuova) fa fallire il test, invece di lasciare
// la riga del titolare vuota accanto. L'eccezione sono le azioni di azioniDelTitolareDentro: la riga
// del titolare senza rotta e la rotta di tutti nominata, nella tabella come personale.
func TestUnaVoceUnPermesso(t *testing.T) {
	titolare := map[string]bool{}
	dentro := map[string]string{} // voce → rotta di tutti che fa anche l'azione del titolare
	for _, r := range tabellaPermessi {
		if r.chi != soloTitolare {
			continue
		}
		if rotta, ok := azioniDelTitolareDentro[r.standalone]; ok {
			if r.goRotta != "" || r.rifiuto == "" {
				t.Errorf("%s: un'azione dentro una rotta di tutti vuole la rotta vuota e il messaggio", r.standalone)
			}
			dentro[r.voce] = rotta
			continue
		}
		titolare[r.voce] = true
	}
	if len(dentro) != len(azioniDelTitolareDentro) {
		t.Errorf("azioni dentro una rotta di tutti: %d righe del titolare per %d nomi", len(dentro), len(azioniDelTitolareDentro))
	}
	trovate := map[string]bool{}
	for _, r := range tabellaPermessi {
		if r.chi == soloTitolare {
			continue
		}
		if rotta, ok := dentro[r.voce]; ok {
			if r.goRotta != rotta || r.chi != personale {
				t.Errorf("%s (%s): la voce ha un'azione del titolare dentro %q, ma questa riga è %q %v", r.standalone, r.voce, rotta, r.goRotta, r.chi)
			}
			trovate[rotta] = true
		}
		if titolare[r.voce] {
			t.Errorf("%s (%s): la voce ha azioni del titolare, ma questa riga è %v", r.standalone, r.voce, r.chi)
		}
	}
	for _, rotta := range azioniDelTitolareDentro {
		if !trovate[rotta] {
			t.Errorf("la rotta %q di un'azione del titolare dentro non è nella tabella", rotta)
		}
	}
	visti := map[string]bool{}
	for _, r := range tabellaPermessi {
		if visti[r.standalone] {
			t.Errorf("%s due volte nella tabella", r.standalone)
		}
		visti[r.standalone] = true
	}
}

// inventario: ACC-05, ACC-17
// Nelle due facce le rotte passano tutte da f.rotta, f.rottaPubblica o f.speciale, così finiscono
// nell'elenco della faccia (la tabella dei permessi per l'interna) e hanno la loro catena (CSRF e
// intestazioni): un mux.Handle diretto sfuggirebbe ai controlli e ai test che iterano sull'elenco.
func TestNessunaRottaFuoriDallaTabella(t *testing.T) {
	file, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range file {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, riga := range strings.Split(string(b), "\n") {
			if !strings.Contains(riga, ".Handle(") && !strings.Contains(riga, ".HandleFunc(") {
				continue
			}
			// Ammessa solo la registrazione dentro registra.
			if f == "ruoli.go" && strings.Contains(riga, "mux.Handle(pattern, h)") {
				continue
			}
			t.Errorf("%s:%d: rotta registrata fuori da f.rotta/f.rottaPubblica/f.speciale: %s", f, i+1, strings.TrimSpace(riga))
		}
	}
}

var reSegnaposto = regexp.MustCompile(`\{[^}]*\}`)

// percorsoDi dà un percorso concreto per un pattern del mux: i segnaposto diventano «1», tranne {storico}
// (il dettaglio dello storico, slice 082), che sta al posto di «history».
func percorsoDi(pattern string) (metodo, percorso string) {
	metodo, percorso, _ = strings.Cut(pattern, " ")
	return metodo, reSegnaposto.ReplaceAllStringFunc(percorso, func(s string) string {
		switch s {
		case "{$}":
			return ""
		case "{storico}":
			return "history"
		}
		return "1"
	})
}

// facciaConRotteDelTitolare: la faccia interna vera più una pagina e un modulo del titolare di
// prova, per provare il meccanismo finché il Go non ha rotte del titolare sue. chiamate conta le
// volte che i gestori di prova sono arrivati a lavorare.
func facciaConRotteDelTitolare(t *testing.T, u *utentiFinti, o clock.Orologio) (http.Handler, *facciaWeb, *atomic.Int32) {
	t.Helper()
	d := dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, u)
	if o != nil {
		d.Orologio = o
	}
	var chiamate atomic.Int32
	lavora := func(w http.ResponseWriter, r *http.Request) {
		chiamate.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("riservato"))
	}
	h, f, err := costruisciInterna(d, func(f *facciaWeb, mux *http.ServeMux) {
		f.rotta(mux, "GET /prova/titolare", soloTitolare, lavora)
		f.rotta(mux, "POST /prova/titolare/{id}", soloTitolare, lavora)
	})
	if err != nil {
		t.Fatal(err)
	}
	return h, f, &chiamate
}

const msgSoloTitolareAtteso = "Operazione riservata al titolare."

// inventario: ACC-05, VEN-33
// Il dipendente che forza un indirizzo del titolare, pagina o modulo con un token valido, va a /
// con «Operazione riservata al titolare.» (non un 403) e il gestore non lavora; un modulo senza
// token è il 403 del CSRF, controllato prima come nello standalone (protect_from_forgery prima di
// require_owner). Senza accesso si va a /login. Il titolare passa. Vale per ogni rotta del
// titolare registrata, comprese quelle che arriveranno. Un'azione del titolare dentro una pagina
// comune (CLI-24, CLI-25) torna invece alla sua pagina con il messaggio della sua riga.
func TestDipendenteForzaLeRotteDelTitolare(t *testing.T) {
	u := &utentiFinti{attivo: true, ruolo: accounts.Dipendente}
	h, f, chiamate := facciaConRotteDelTitolare(t, u, nil)
	var delTitolare []string
	rifiuti := map[string]string{}
	for _, r := range f.rotte {
		if r.chi == soloTitolare {
			delTitolare = append(delTitolare, r.pattern)
			rifiuti[r.pattern] = r.rifiuto
		}
	}
	if len(delTitolare) < 2 {
		t.Fatalf("rotte del titolare: %v", delTitolare)
	}
	for _, pattern := range delTitolare {
		metodo, percorso := percorsoDi(pattern)
		// Un'azione del titolare dentro una pagina comune (azioneDelTitolare) torna alla sua pagina
		// con il suo messaggio; le rotte del titolare vanno a / con quello generico.
		dove, msg := "/", msgSoloTitolareAtteso
		if rifiuti[pattern] != "" {
			dove, msg = path.Dir(percorso), rifiuti[pattern]
		}
		// La chiusura dell'evento d'emergenza sta nell'indice (il riquadro dell'evento aperto), come lo standalone:
		// il dipendente torna all'indice, non alla pagina dell'evento.
		if pattern == "POST /emergenza/{id}/chiudi" {
			dove = "/emergenza"
		}
		// Nella pagina il messaggio è escapato (l'apostrofo di «d'emergenza» è &#39;).
		msg = html.EscapeString(msg)
		fuori := nuovoBrowser(t, h)
		fuori.vai("GET", "/login", nil, nil)
		var form url.Values
		if metodo == "POST" {
			form = url.Values{"_csrf_token": {fuori.token}}
		}
		if r := fuori.vai(metodo, percorso, form, nil); !redirectA(r, "/login") {
			t.Errorf("%s senza accesso: %d %q", pattern, r.codice, r.location)
		}

		b := nuovoBrowser(t, h)
		b.entra(emailProva, passwordProva)
		b.vai("GET", "/", nil, nil)
		if metodo == "POST" {
			if r := b.vai("POST", percorso, url.Values{"x": {"1"}}, nil); r.codice != 403 {
				t.Errorf("%s del dipendente senza token: %d", pattern, r.codice)
			}
			form = url.Values{"_csrf_token": {b.token}}
		} else {
			form = nil
		}
		r := b.vai(metodo, percorso, form, map[string]string{"Sec-Fetch-Dest": "document"})
		// Il POST viene dalla home, senza il segno della pagina della scheda: il ritorno alla scheda è
		// senza segno, e la scheda si apre con la sua riga (D-44, segni.go).
		if !redirectA(r, dove) {
			t.Errorf("%s del dipendente: %d %q", pattern, r.codice, r.location)
		}
		if r.h.Get("Content-Security-Policy") == "" {
			t.Errorf("%s: il redirect non ha le intestazioni delle pagine", pattern)
		}
		if r := b.vai("GET", "/", nil, nil); r.codice != 200 || !strings.Contains(r.corpo, msg) {
			t.Errorf("%s: la pagina dopo non dice %q", pattern, msg)
		}
		if r := b.vai("GET", "/", nil, nil); strings.Contains(r.corpo, msg) {
			t.Errorf("%s: il messaggio resta anche alla seconda pagina", pattern)
		}
	}
	if n := chiamate.Load(); n != 0 {
		t.Fatalf("il gestore del titolare ha lavorato %d volte per il dipendente", n)
	}
	// Il titolare passa, con il token per i moduli.
	u.cambiaRuolo(accounts.Titolare)
	b := nuovoBrowser(t, h)
	b.entra(emailProva, passwordProva)
	b.vai("GET", "/", nil, nil)
	if r := b.vai("GET", "/prova/titolare", nil, nil); r.codice != 200 || r.corpo != "riservato" {
		t.Errorf("pagina del titolare: %d", r.codice)
	}
	if r := b.vai("POST", "/prova/titolare/7", url.Values{"_csrf_token": {b.token}}, nil); r.codice != 200 {
		t.Errorf("modulo del titolare: %d", r.codice)
	}
	if n := chiamate.Load(); n != 2 {
		t.Errorf("chiamate del titolare: %d", n)
	}
}

// inventario: ACC-04, ACC-05, VEN-33
// (VEN-33: le rotte delle vendite del titolare passano dallo stesso f.rotta e azioneDelTitolare, quindi il declassamento
// vale subito anche per loro.)
// Il ruolo si rilegge a ogni richiesta: un titolare declassato perde le pagine del titolare al
// clic dopo, un dipendente promosso le trova, senza rifare l'accesso.
func TestRuoloRilettoAOgniRichiesta(t *testing.T) {
	u := &utentiFinti{attivo: true}
	h, _, _ := facciaConRotteDelTitolare(t, u, nil)
	b := nuovoBrowser(t, h)
	b.entra(emailProva, passwordProva)
	if r := b.vai("GET", "/prova/titolare", nil, nil); r.codice != 200 {
		t.Fatalf("titolare: %d", r.codice)
	}
	u.cambiaRuolo(accounts.Dipendente)
	if r := b.vai("GET", "/prova/titolare", nil, nil); !redirectA(r, "/") {
		t.Errorf("titolare declassato: %d %q", r.codice, r.location)
	}
	if r := b.vai("GET", "/", nil, nil); r.codice != 200 || !strings.Contains(r.corpo, msgSoloTitolareAtteso) {
		t.Errorf("declassato: la home non lo dice (%d)", r.codice)
	}
	u.cambiaRuolo(accounts.Titolare)
	if r := b.vai("GET", "/prova/titolare", nil, nil); r.codice != 200 {
		t.Errorf("dipendente promosso: %d", r.codice)
	}
}

// inventario: ACC-05
// Il dipendente usa le rotte di tutti (la home) come il titolare.
func TestDipendenteUsaLeRotteDiTutti(t *testing.T) {
	u := &utentiFinti{attivo: true, ruolo: accounts.Dipendente}
	b := nuovoBrowser(t, mustInterna(t, dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, u)))
	if r := b.entra(emailProva, passwordProva); !redirectA(r, "/") {
		t.Fatalf("accesso del dipendente: %d", r.codice)
	}
	if r := b.vai("GET", "/", nil, nil); r.codice != 200 || strings.Contains(r.corpo, msgSoloTitolareAtteso) {
		t.Errorf("home del dipendente: %d", r.codice)
	}
	if r := b.vai("POST", "/logout", url.Values{"_csrf_token": {b.token}}, nil); !redirectA(r, "/login") {
		t.Errorf("uscita del dipendente: %d", r.codice)
	}
}

func mustInterna(t *testing.T, d Dipendenze) http.Handler {
	t.Helper()
	h, err := Interna(d)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// inventario: ACC-01, ACC-04
// D-31 (Stefano, 30/10/2026): la sessione vale al massimo 30 giorni dall'accesso, e l'uso non la
// rinnova. Scaduta, la richiesta è come senza accesso: /login con «Devi accedere per continuare.»
// e la pagina chiesta ricordata.
func TestSessioneDuraTrentaGiorni(t *testing.T) {
	o := clock.NuovoFinto(time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC))
	h, _, _ := facciaConRotteDelTitolare(t, &utentiFinti{attivo: true}, o)
	b := nuovoBrowser(t, h)
	b.entra(emailProva, passwordProva)
	// Ventinove giorni di uso, uno al giorno (passa anche il cambio dell'ora di marzo).
	for range 29 {
		o.Sposta(24 * time.Hour)
		if r := b.vai("GET", "/prova/titolare", nil, nil); r.codice != 200 {
			t.Fatalf("giorno %v: %d", o.Adesso(), r.codice)
		}
	}
	o.Imposta(time.Date(2026, 3, 31, 7, 59, 59, 0, time.UTC))
	if r := b.vai("GET", "/", nil, nil); r.codice != 200 {
		t.Fatalf("un secondo prima dei 30 giorni: %d", r.codice)
	}
	o.Sposta(time.Second)
	if r := b.vai("GET", "/prova/titolare", nil, map[string]string{"Sec-Fetch-Dest": "document"}); !redirectA(r, "/login") {
		t.Fatalf("a 30 giorni esatti: %d %q", r.codice, r.location)
	}
	if r := b.vai("GET", "/login", nil, nil); r.codice != 200 || !strings.Contains(r.corpo, msgAccedi) {
		t.Errorf("dopo la scadenza: %d", r.codice)
	}
	if r := b.entra(emailProva, passwordProva); !redirectA(r, "/prova/titolare") {
		t.Errorf("nuovo accesso: %d %q", r.codice, r.location)
	}
	o.Sposta(29 * 24 * time.Hour)
	if r := b.vai("GET", "/", nil, nil); r.codice != 200 {
		t.Errorf("il nuovo accesso conta da capo: %d", r.codice)
	}
}

// inventario: ACC-04
// Un cookie firmato senza l'istante dell'accesso, o con un istante oltre i 30 giorni, non vale
// (D-31); nemmeno se l'account è attivo e la versione giusta.
func TestSessioneSenzaAccessoValido(t *testing.T) {
	o := clock.NuovoFinto(time.Date(2026, 10, 30, 9, 0, 0, 0, time.UTC))
	// La sessione «n» c'è sul server (D-192): i rifiuti vengono solo dall'istante dell'accesso.
	d := dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, &utentiFinti{attivo: true, aperte: map[string]bool{"n": true}})
	d.Orologio = o
	b := nuovoBrowser(t, mustInterna(t, d))
	s := sessioniPer(d.ChiaveSessione, "interna")
	for nome, accesso := range map[string]int64{
		"senza istante": 0,
		"negativo":      -1,
		"oltre 30 gg":   o.Adesso().Add(-30 * 24 * time.Hour).Unix(),
		// Accesso registrato con l'orologio avanti, poi corretto: non deve durare 30 giorni più
		// l'errore (review della 008c). Oltre i 5 minuti di tolleranza la sessione non vale.
		"accesso nel futuro": o.Adesso().Add(5*time.Minute + time.Second).Unix(),
	} {
		rec := httptest.NewRecorder()
		s.scrivi(rec, datiSessione{Utente: 1, Nonce: "n", Accesso: accesso}, o.Adesso())
		imposta(b, "__Host-gestrip_sessione_interna", rec.Result().Cookies()[0].Value)
		if r := b.vai("GET", "/", nil, nil); !redirectA(r, "/login") {
			t.Errorf("%s: %d", nome, r.codice)
		}
	}
	rec := httptest.NewRecorder()
	s.scrivi(rec, datiSessione{Utente: 1, Nonce: "n", Accesso: o.Adesso().Add(-time.Hour).Unix()}, o.Adesso())
	imposta(b, "__Host-gestrip_sessione_interna", rec.Result().Cookies()[0].Value)
	if r := b.vai("GET", "/", nil, nil); r.codice != 200 {
		t.Errorf("accesso di un'ora fa: %d", r.codice)
	}
	rec = httptest.NewRecorder()
	s.scrivi(rec, datiSessione{Utente: 1, Nonce: "n", Accesso: o.Adesso().Add(5 * time.Minute).Unix()}, o.Adesso())
	imposta(b, "__Host-gestrip_sessione_interna", rec.Result().Cookies()[0].Value)
	if r := b.vai("GET", "/", nil, nil); r.codice != 200 {
		t.Errorf("accesso 5 minuti avanti (orologio ritoccato da NTP): %d", r.codice)
	}
}

// inventario: ACC-04, ACC-17
// Con un accesso il cookie di sessione ha Max-Age, il tempo che manca ai 30 giorni dall'accesso
// (D-31; come lo standalone dalla sua slice 223, max_age di 30 giorni): il telefono non lo perde
// chiudendo il browser o la PWA, e lo butta quando il server lo rifiuterebbe comunque. Una
// riscrittura più tardi (un flash) non lo allunga. Senza accesso (solo il ritorno o un flash) il
// cookie resta senza Max-Age; gli altri attributi non cambiano.
func TestMaxAgeDelCookieDiSessione(t *testing.T) {
	const nome = "__Host-gestrip_sessione_interna"
	o := clock.NuovoFinto(time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC))
	h, _, _ := facciaConRotteDelTitolare(t, &utentiFinti{attivo: true, ruolo: accounts.Dipendente}, o)
	b := nuovoBrowser(t, h)
	// Senza accesso: la pagina chiesta è ricordata, il cookie non ha Max-Age.
	r := b.vai("GET", "/prova/titolare", nil, map[string]string{"Sec-Fetch-Dest": "document"})
	if !redirectA(r, "/login") {
		t.Fatalf("senza accesso: %d %q", r.codice, r.location)
	}
	attributiCookie(t, r.h, nome, 0)
	r = b.entra(emailProva, passwordProva)
	attributiCookie(t, r.h, nome, trentaGiorni)
	// Dieci giorni dopo il dipendente forza una pagina del titolare: il flash riscrive il cookie,
	// con i 20 giorni che restano; anche quando la pagina dopo consuma il flash.
	o.Sposta(10*24*time.Hour + 30*time.Second)
	restano := 20*24*60*60 - 30
	r = b.vai("GET", "/prova/titolare", nil, nil)
	if !redirectA(r, "/") || setCookie(r.h, nome) == nil {
		t.Fatalf("pagina del titolare forzata: %d %q %q", r.codice, r.location, r.h.Values("Set-Cookie"))
	}
	attributiCookie(t, r.h, nome, restano)
	r = b.vai("GET", "/", nil, nil)
	if r.codice != 200 || !strings.Contains(r.corpo, msgSoloTitolareAtteso) || setCookie(r.h, nome) == nil {
		t.Fatalf("flash: %d %q", r.codice, r.h.Values("Set-Cookie"))
	}
	attributiCookie(t, r.h, nome, restano)
	// Un secondo prima della fine il Max-Age è 1, mai 0 (senza Max-Age) né negativo (cancellato).
	o.Imposta(time.Date(2026, 3, 31, 7, 59, 59, 0, time.UTC))
	if r := b.vai("GET", "/prova/titolare", nil, nil); !redirectA(r, "/") {
		t.Fatalf("un secondo prima: %d %q", r.codice, r.location)
	} else {
		attributiCookie(t, r.h, nome, 1)
	}
	// Scaduta la sessione, il cookie riscritto è senza accesso e torna senza Max-Age.
	o.Sposta(time.Second)
	r = b.vai("GET", "/prova/titolare", nil, map[string]string{"Sec-Fetch-Dest": "document"})
	if !redirectA(r, "/login") {
		t.Fatalf("scaduta: %d %q", r.codice, r.location)
	}
	attributiCookie(t, r.h, nome, 0)
	// scrivi da sola, con un accesso già oltre i 30 giorni (il server non lo riscrive, ma il
	// Max-Age non deve mai valere 0 o meno): 1.
	s := sessioniPer(dipendenzeProva(nil, nil, nil).ChiaveSessione, "interna")
	rec := httptest.NewRecorder()
	s.scrivi(rec, datiSessione{Utente: 1, Accesso: o.Adesso().Add(-31 * 24 * time.Hour).Unix()}, o.Adesso())
	attributiCookie(t, rec.Header(), nome, 1)
}
