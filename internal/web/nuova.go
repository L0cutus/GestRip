package web

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
)

// La pagina «Nuova riparazione» (RIP-H-29…39, 41), come render(%{live_action: :new}) e
// save_repair/3 di WorkshopLive dello standalone, senza LiveView e senza JavaScript obbligatorio:
//   - GET /nuova disegna il modulo con la data di oggi in negozio; carica solo le scelte dei menu
//     (nessuna lettura della lista, nessun audit);
//   - POST /nuova legge solo i campi di @intake_fields (repair[…]) tolto bag_number: ogni altro campo
//     si scarta;
//   - D-64 (slice 053): niente campo «N° Busta». Il numero interno lo assegna sempre il contatore
//     dell'anno della data di accettazione, e un repair[bag_number] mandato da un modulo vecchio o
//     forgiato si ignora (risposta 8 di Stefano, 05/11/2026). Il campo del codice QR è «Etichetta
//     (0045/26)» con il 📷: il codice letto, o il numero scritto a mano che la creazione risolve
//     (buste.EtichettaScritta). Un'etichetta già su una busta aperta si avvisa una volta (campo
//     nascosto gemelle_avvisate con il codice risolto, come qr_avvisato) e poi si salva lo stesso;
//     dopo il salvataggio la home dice «Busta 0045/26 salvata» (studio D-64, punto (d)) con il numero
//     visibile (buste.NumeroVisibile), al posto di «Riparazione N creata.» dello standalone. Un
//     codice che somiglia a un'etichetta senza esserlo («45/2026», «0045-26») si avvisa una volta
//     allo stesso modo (forma_avvisata, slice 055d) e poi si salva com'è;
//   - l'avviso del QR mancante (slice 209) è uno stato della pagina nello standalone (qr_warned):
//     qui viaggia nel campo nascosto qr_avvisato, che il modulo porta solo dopo l'avviso; una
//     pagina nuova non lo ha, quindi l'avviso vale per una busta;
//   - gli errori ridisegnano il modulo con i valori scritti; un salvataggio riuscito torna alla
//     home con «Busta 0045/26 salvata» (push_patch a / nello standalone, con «Riparazione N creata.»).
//
// Il link pubblico della busta (<indirizzo_pubblico>/r/<token>, «Link cliente» o «Link
// dell'oreficeria») si mostra una volta sulla home, dal deposito in memoria (linkunavolta.go): mai
// nella risposta al POST, nel redirect, nel cookie di sessione (leggibile) o nel registro.
//
// Le foto scelte prima di generare la busta (RIP-H-40, slice 040b) non arrivano mai qui: restano nel
// browser e la coda di app.js le manda dopo a POST /repairs/{id}/photos (coda_foto.go). Il modulo
// porta la sua chiave casuale (intake_key, come la chiave nel socket dello standalone: nuova a ogni
// pagina, la stessa dopo un rifiuto o l'avviso del QR) e quante foto tiene il browser
// (intake_photos). Una busta salvata con delle foto mette nell'esito id, numero e chiave
// (fotoDaMandare): la home li disegna una volta, e il browser manda le foto solo se la chiave è
// quella del modulo da cui le ha scelte. La chiave non va in un indirizzo né nel registro.

// Buste è quello che le pagine chiedono alle buste (internal/buste).
type Buste interface {
	Scelte(ctx context.Context) (buste.Scelte, error)
	ClientiNoti(ctx context.Context) ([]buste.ClienteNoto, error) // il «Dettato AI» (slice 108, dettato.go)
	// La raccolta dei dettati della pagina dell'assistente (slice 114, raccolta_pagina.go).
	StatoRaccolta(ctx context.Context) (buste.StatoRaccolta, error)
	ImpostaRaccolta(ctx context.Context, accesa bool, c audit.Contesto) error
	NuovoLottoRaccolta(ctx context.Context, c audit.Contesto) error
	EscludiBustaDallaRaccolta(ctx context.Context, numero string, c audit.Contesto) (string, error)
	EscludiClienteDallaRaccolta(ctx context.Context, numero string, c audit.Contesto) (string, int64, error)
	// «🎙️ Escludi dalla raccolta dettati» della scheda (slice 115, raccolta_scheda.go).
	EscludiClienteDellaBusta(ctx context.Context, busta int64, c audit.Contesto) (int64, bool, error)
	// «🗑 Sposta nel cestino» della scheda (slice 136, cestino.go).
	SpostaNelCestino(ctx context.Context, id int64, c audit.Contesto) (int64, error)
	// Lo spostamento di una vendita nel cestino (slice 158, vendita_cestino.go): il cestino delle vendite sta nelle buste.
	SpostaVenditaNelCestino(ctx context.Context, id int64, c audit.Contesto) error
	// La pagina «🗑 Cestino» e il ripristino (slice 137, cestino_pagina.go).
	Cestino(ctx context.Context) (buste.Cestino, error)
	RipristinaDalCestino(ctx context.Context, famiglia buste.FamigliaCestino, id int64, c audit.Contesto) error
	// «Elimina definitivamente» della pagina del cestino (slice 140, cestino_pagina.go).
	EliminaDalCestino(ctx context.Context, famiglia buste.FamigliaCestino, id int64, c audit.Contesto, confermata bool) (buste.Eliminazione, error)
	// La durata del cestino nelle impostazioni (slice 138, cestino_durata.go).
	GiorniCestino(ctx context.Context) (int64, error)
	SalvaGiorniCestino(ctx context.Context, v buste.ValoreGiorniCestino, c audit.Contesto) (string, error)
	// La conservazione delle foto nelle impostazioni (slice 141, conservazione_foto.go).
	ConservazioneFoto(ctx context.Context) (buste.ConservazioneFoto, error)
	SalvaConservazioneFoto(ctx context.Context, m buste.ModuloConservazioneFoto, c audit.Contesto) (buste.ErroriConservazioneFoto, error)
	GemelleAperteDi(ctx context.Context, codice string) (*buste.GemelleAperte, error)
	Crea(ctx context.Context, a buste.Accettazione, c audit.Contesto) (buste.Creata, error)
	ApriScheda(ctx context.Context, id string, c audit.Contesto) (buste.Scheda, error)
	Scheda(ctx context.Context, id int64) (buste.Scheda, error)
	Modifica(ctx context.Context, id int64, m buste.Modifica, compraOro *bool, c audit.Contesto) (buste.Modificata, error)
	TogliData(ctx context.Context, id int64, c audit.Contesto) error
	CambiaStato(ctx context.Context, id int64, stato string, c audit.Contesto) (buste.Cambio, error)
	// Le azioni del riquadro della lista (slice 056, lista_azioni.go).
	PassoRapido(ctx context.Context, id int64, stato string, c audit.Contesto) (buste.Cambio, error)
	CambiaStatoDallaLista(ctx context.Context, id int64, stato string, c audit.Contesto) (buste.Cambio, error)
	CambiaFissata(ctx context.Context, id int64, c audit.Contesto) (bool, error)
	Riapri(ctx context.Context, id int64, stato, motivo string, c audit.Contesto) (buste.Cambio, error)
	Attesa(ctx context.Context, id int64, azione, motivo string, c audit.Contesto) (bool, error)
	RevocaLink(ctx context.Context, id int64, c audit.Contesto) (bool, error)
	NuovoLink(ctx context.Context, id int64, c audit.Contesto) (buste.LinkNuovo, error)
	PaginaCliente(ctx context.Context, token string) (buste.PaginaCliente, error)
	ApprovaPreventivo(ctx context.Context, token string, c audit.Contesto) error
	RifiutaPreventivo(ctx context.Context, token, motivo string, c audit.Contesto) error
	LeggiFotoCliente(ctx context.Context, token, foto string, v buste.Variante, c audit.Contesto) (*buste.MediaFoto, error)
	RevocaRisposta(ctx context.Context, id int64, risposta string, c audit.Contesto) error
	// La conversazione (slice 063, conversazione.go) e la campanella (guscio.go).
	ConversazioneCliente(ctx context.Context, token string) ([]buste.Messaggio, error)
	ScriviMessaggioCliente(ctx context.Context, token, testo string, c audit.Contesto) error
	// I link storici della vecchia app (pagina_storica.go).
	PaginaStorica(ctx context.Context, scritto string, cred buste.CredenzialeStorica, c audit.Contesto) (buste.PaginaCliente, error)
	ConversazioneStorica(ctx context.Context, scritto string, cred buste.CredenzialeStorica, c audit.Contesto) ([]buste.Messaggio, error)
	ScriviMessaggioStorico(ctx context.Context, scritto string, cred buste.CredenzialeStorica, testo string, c audit.Contesto) error
	LeggiFotoStorica(ctx context.Context, slug, file, firma, scad string, v buste.Variante, c audit.Contesto) (*buste.MediaFoto, error)
	// Le pagine pubbliche dell'artigiano (artigiano.go, slice 084).
	PaginaArtigiano(ctx context.Context, id, gettone string, c audit.Contesto) (buste.PaginaArtigiano, error)
	PaginaArtigianoStorica(ctx context.Context, scritto, gettone string, c audit.Contesto) (buste.PaginaArtigiano, error)
	LeggiFotoArtigiano(ctx context.Context, id, gettone, foto string, v buste.Variante, c audit.Contesto) (*buste.MediaFoto, error)
	LeggiFotoArtigianoStorica(ctx context.Context, scritto, gettone, file string, v buste.Variante, c audit.Contesto) (*buste.MediaFoto, error)
	// La pagina pubblica del lotto e le sue foto (lotto_pubblico.go, slice 092).
	PaginaLottoPubblica(ctx context.Context, gettone string) (buste.PaginaLottoPubblico, error)
	LeggiFotoLotto(ctx context.Context, gettone, busta, foto string, v buste.Variante, c audit.Contesto) (*buste.MediaFoto, error)
	// L'avviso email della pagina del cliente e della pagina storica (email_cliente.go, slice 070).
	EmailDisponibile(ctx context.Context, base string) (bool, error)
	RiquadroEmail(ctx context.Context, id int64, storico bool) (*buste.RiquadroEmail, error)
	ChiediEmailCliente(ctx context.Context, token string, rich buste.RichiestaEmail, base string, c audit.Contesto) error
	ChiediEmailStorica(ctx context.Context, scritto string, cred buste.CredenzialeStorica, rich buste.RichiestaEmail, base string, c audit.Contesto) error
	DisattivaEmailCliente(ctx context.Context, token string, c audit.Contesto) error
	DisattivaEmailStorica(ctx context.Context, scritto string, cred buste.CredenzialeStorica, c audit.Contesto) error
	ControllaConferma(ctx context.Context, tok string) (buste.EsitoConferma, error)
	ConfermaEmail(ctx context.Context, tok string, c audit.Contesto) (buste.EsitoConferma, error)
	ControllaStop(tok string) error
	DisattivaConLink(ctx context.Context, tok string, c audit.Contesto) error
	MandaLinkDisattivazione(ctx context.Context, indirizzo, base string, c audit.Contesto) (int, error)
	RispondiAlCliente(ctx context.Context, id int64, testo string, c audit.Contesto) error
	// Gli avvisi Telegram al cliente (telegram_avvisi.go e conversazione.go, slice 074).
	AutorizzaNotificaTelegram(ctx context.Context, n *buste.NotificaTelegram, c audit.Contesto) (int, error)
	NotificaNuovoMessaggio(ctx context.Context, id int64, testo string, c audit.Contesto) (int, error)
	// L'anteprima del cliente dalla scheda (anteprima_cliente.go) e il profilo del negozio per /m/ e
	// /privacy (portale_privacy.go).
	AnteprimaCliente(ctx context.Context, id string, c audit.Contesto) (buste.PaginaCliente, error)
	LeggiProfiloNegozio(ctx context.Context) (buste.ProfiloNegozio, error)
	// Il logo e le icone del negozio sulle due facce (marchio.go, slice 170).
	LeggiImmagineNegozio(ctx context.Context, tipo string) (buste.ImmagineNegozio, bool, error)
	// Il caricamento del logo e la sezione «Logo e icone» della pagina del negozio (logo.go, slice 171).
	VersioneLogo(ctx context.Context) (string, error)
	PreferenzeLogo(ctx context.Context) (buste.SceltaLogo, error)
	SostituisciLogo(ctx context.Context, in []byte, m buste.ModuloLogo, c audit.Contesto) (buste.SceltaLogo, error)
	// Il profilo del negozio nella pagina «Impostazioni del negozio» (negozio.go, slice 087).
	ProfiloPerModulo(ctx context.Context) (map[string]string, error)
	SalvaProfilo(ctx context.Context, m buste.ModuloProfilo, c audit.Contesto) error
	// La sezione «Stima tempi» della stessa pagina (negozio.go, slice 102).
	PaginaStima(ctx context.Context) (buste.PaginaStima, error)
	SalvaStima(ctx context.Context, m buste.ModuloStima, c audit.Contesto) error
	// La sezione «Operatività» della stessa pagina (negozio.go, slice 169): le impostazioni della home.
	LeggiImpostazioniHome(ctx context.Context) (buste.ImpostazioniHome, error)
	SalvaOperativita(ctx context.Context, m buste.ModuloOperativita, c audit.Contesto) error
	// I colori della barra (negozio.go e guscio.go, slice 172): la sezione della stessa pagina e lo style della barra.
	LeggiAspetto(ctx context.Context) (buste.Aspetto, error)
	SalvaAspetto(ctx context.Context, m buste.ModuloAspetto, c audit.Contesto) (buste.Aspetto, error)
	// Il popup dell'avviso e l'avviso di ritiro (avvisi.go, slice 066).
	ApriAvviso(ctx context.Context, id int64, scopo buste.ScopoAvviso) (buste.BozzaAvviso, error)
	InviaAvviso(ctx context.Context, id int64, dis buste.Disegnata, testo, base string, c audit.Contesto) (buste.AvvisoInviato, error)
	AnnunciaRitiro(ctx context.Context, id int64, base string, c audit.Contesto) (buste.AvvisoInviato, error)
	AzzeraAvviso(ctx context.Context, id int64, c audit.Contesto) error
	TogliInvio(ctx context.Context, id, invio int64, c audit.Contesto) error
	TestoModello(ctx context.Context, f buste.Famiglia) (string, error)
	SalvaModello(ctx context.Context, f buste.Famiglia, testo string, c audit.Contesto) (string, error)
	// L'iscrizione Telegram della pagina del cliente, della pagina storica e dei messaggi WhatsApp
	// (telegram_cliente.go, slice 072).
	LinkTelegram(ctx context.Context, token, base string, c audit.Contesto) (string, error)
	TelegramDisponibile(ctx context.Context, base string) (bool, error)
	RiquadroTelegram(ctx context.Context, id int64, storico bool) (*buste.RiquadroTelegram, error)
	IscriviTelegramCliente(ctx context.Context, token, base string, c audit.Contesto) (string, error)
	IscriviTelegramStorica(ctx context.Context, scritto string, cred buste.CredenzialeStorica, base string, c audit.Contesto) (string, error)
	DisattivaTelegramCliente(ctx context.Context, token string, c audit.Contesto) error
	DisattivaTelegramStorica(ctx context.Context, scritto string, cred buste.CredenzialeStorica, c audit.Contesto) error
	LeggiCampanella(ctx context.Context) (buste.Campanella, error)
	LeggiFotoPersonale(ctx context.Context, busta, foto string, v buste.Variante, c audit.Contesto) (*buste.MediaFoto, error)
	LeggiMiniaturaCoperta(ctx context.Context, busta, foto string, c audit.Contesto) (*buste.MediaFoto, error)
	// Le foto della scheda (foto_scheda.go).
	ElencoFoto(ctx context.Context, busta int64) ([]buste.Foto, error)
	AllegaFoto(ctx context.Context, busta int64, cs []buste.Caricamento, s *buste.Sessione, c audit.Contesto) ([]buste.Foto, error)
	ImpostaVisibilita(ctx context.Context, busta, foto int64, pubblico string, visibile bool, c audit.Contesto) (buste.Foto, error)
	RimuoviFoto(ctx context.Context, busta, foto int64, c audit.Contesto) error
	// La coda delle foto di «Nuova riparazione» (coda_foto.go), con l'identificativo d'invio (D-58).
	EsisteBusta(ctx context.Context, busta int64) (bool, error)
	AllegaFotoConInvio(ctx context.Context, busta int64, x buste.Caricamento, invio string, s *buste.Sessione, c audit.Contesto) (buste.Foto, bool, error)
	// La ricevuta PDF (ricevuta.go).
	Ricevuta(ctx context.Context, id string, c audit.Contesto, fai func(buste.DatiRicevuta) ([]byte, error)) ([]byte, buste.DatiRicevuta, error)
	// L'etichetta busta e la scheda PDF (documenti.go).
	Etichetta(ctx context.Context, id string, c audit.Contesto, fai func(buste.DatiEtichetta) ([]byte, error)) ([]byte, buste.DatiEtichetta, error)
	SchedaPDF(ctx context.Context, id string, c audit.Contesto, fai func(buste.DatiSchedaPDF) ([]byte, error)) ([]byte, buste.DatiSchedaPDF, error)
	// Il report multi-scheda A4 (report.go).
	Report(ctx context.Context, ids []int64, c audit.Contesto, fai func(buste.DatiReport) ([]byte, error)) ([]byte, buste.DatiReport, error)
	IdsDaiFiltri(ctx context.Context, f buste.Filtri) ([]int64, error)
	// Le etichette QR prenumerate (etichette_qr.go).
	ModuloEtichette(ctx context.Context) (buste.ModuloEtichette, error)
	GeneraEtichette(ctx context.Context, f buste.FoglioEtichette, c audit.Contesto, fai func(buste.FoglioEtichette) ([]byte, error)) ([]byte, error)
	AzzeraEtichette(ctx context.Context, nuovoAnno bool, anno int64, c audit.Contesto) error
	// La stampa diretta (stampanti.go).
	ScelteStampa(ctx context.Context) (buste.ScelteStampa, error)
	SalvaScelteStampa(ctx context.Context, s buste.ScelteStampa, c audit.Contesto) error
	StampaEtichetteAccettata(ctx context.Context, f buste.FoglioEtichette, coda, lavoro string, c audit.Contesto) (int64, error)
	EtichettaDaStampare(ctx context.Context, id string, fai func(buste.DatiEtichetta) ([]byte, error)) ([]byte, buste.DatiEtichetta, error)
	StampaEtichettaAccettata(ctx context.Context, e buste.DatiEtichetta, coda, lavoro string, c audit.Contesto) error
	StampaEtichetteNonSalvata(ctx context.Context, f buste.FoglioEtichette, coda, lavoro string, c audit.Contesto) error
	StampaEtichettaNonSalvata(ctx context.Context, e buste.DatiEtichetta, coda, lavoro string, c audit.Contesto) error
	// La firma di consegna (firma.go).
	ApriFirma(ctx context.Context, id string) (buste.PaginaFirma, error)
	CatturaFirma(ctx context.Context, id, campo, ritirata string, c audit.Contesto) error
	LeggiFirma(ctx context.Context, id string, c audit.Contesto) ([]byte, error)
	AzzeraFirma(ctx context.Context, id string, c audit.Contesto) error
	// La lista della home (home.go).
	Lista(ctx context.Context, f buste.Filtri) (buste.Lista, error)
	RegistraLista(ctx context.Context, chiavi []string, c audit.Contesto) error
	// La galleria della home (slice 057, galleria.go).
	Galleria(ctx context.Context, ids []int64) (map[int64]buste.PrimaFoto, error)
	RegistraGalleria(ctx context.Context, fotoIDs []int64, c audit.Contesto) error
	// La ricerca della home (slice 052): la selezione per smistare una ricerca scritta e la scansione.
	Selezione(ctx context.Context, f buste.Filtri, limite int) (int64, []int64, error)
	CercaPerQR(ctx context.Context, codice string, ancheNessuna bool, c audit.Contesto) ([]buste.RigaQR, error)
	// Il pannello delle azioni dopo la scansione (slice 054, pannello_qr.go).
	RigaPerQR(ctx context.Context, id int64) (buste.RigaQR, error)
	AvanzaDaQR(ctx context.Context, id int64, statoVisto string, c audit.Contesto) (buste.Cambio, error)
	PreventivoDaQR(ctx context.Context, id int64, c audit.Contesto) (buste.Cambio, error)
	// L'anagrafica degli artigiani (slice 076, anagrafiche.go).
	Artigiani(ctx context.Context) ([]buste.Artigiano, error)
	CreaArtigiano(ctx context.Context, d buste.DatiArtigiano, c audit.Contesto) (buste.Artigiano, error)
	ModificaArtigiano(ctx context.Context, id int64, d buste.DatiArtigiano, c audit.Contesto) (buste.Artigiano, error)
	EliminaArtigiano(ctx context.Context, id int64, c audit.Contesto) error
	// L'anagrafica delle oreficerie clienti (slice 086, anagrafiche.go).
	Oreficerie(ctx context.Context) ([]buste.OreficeriaCliente, error)
	CreaOreficeria(ctx context.Context, d buste.DatiOreficeria, c audit.Contesto) (buste.OreficeriaCliente, error)
	ModificaOreficeria(ctx context.Context, id int64, d buste.DatiOreficeria, c audit.Contesto) (buste.OreficeriaCliente, error)
	// I lotti d'avviso alle oreficerie (slice 088, lotti.go).
	PulisciLottiVuoti(ctx context.Context) (int64, error)
	LottiApertiOggi(ctx context.Context) ([]buste.LottoAperto, error)
	ApriLotto(ctx context.Context, oreficeria int64, c audit.Contesto) (int64, error)
	// La pagina di un lotto (slice 089, lotto.go).
	LottoAvviso(ctx context.Context, id int64) (buste.LottoAvviso, error)
	BusteDelLotto(ctx context.Context, lotto int64) ([]buste.BustaDelLotto, error)
	CandidateDelLotto(ctx context.Context, l buste.LottoAvviso) ([]buste.BustaDelLotto, error)
	AggiungiAlLotto(ctx context.Context, lotto int64, q buste.RichiestaLotto, c audit.Contesto) (buste.BustaDelLotto, error)
	TogliDalLotto(ctx context.Context, lotto, busta int64, c audit.Contesto) (buste.BustaDelLotto, error)
	// «📤 Chiudi e invia» del lotto (slice 091, lotto_invio.go).
	InviaLotto(ctx context.Context, lotto int64, base string, c audit.Contesto) (buste.LottoInviato, error)
	// Lo storico dei lotti inviati e il reinvio (slice 093, lotti_storico.go).
	StoricoLotti(ctx context.Context) ([]buste.LottoStorico, error)
	LottoDelloStorico(ctx context.Context, id int64) (buste.LottoAvviso, error)
	PreparaReinvio(ctx context.Context, lotto int64, base string) (buste.ReinvioLotto, error)
	RegistraReinvio(ctx context.Context, lotto int64, x buste.ReinvioLotto, scelto bool, c audit.Contesto) (int64, error)
	ReinvioInVigore(ctx context.Context, lotto int64, x buste.ReinvioLotto) (bool, error)
	SpegniLinkLotto(ctx context.Context, lotto int64, c audit.Contesto) error
	RevocaLinkArtigiano(ctx context.Context, id int64, c audit.Contesto) error
	// Le consegne all'artigiano (slice 077, consegne.go).
	PulisciConsegneVuote(ctx context.Context) (int64, error)
	ArtigianiDelMenu(ctx context.Context) ([]buste.ArtigianoDelMenu, error)
	ConsegneInRaccolta(ctx context.Context) ([]buste.ConsegnaInRaccolta, error)
	ApriConsegna(ctx context.Context, artigiano int64) (int64, error)
	ConsegnaArtigiano(ctx context.Context, id int64) (buste.ConsegnaArtigiano, error)
	BusteDellaConsegna(ctx context.Context, id int64) ([]buste.BustaInConsegna, error)
	AggiungiAllaConsegna(ctx context.Context, consegna int64, codice string, l buste.Lettura) (buste.Aggiunta, error)
	TogliDallaConsegna(ctx context.Context, consegna, busta int64) error
	ConfermaConsegna(ctx context.Context, consegna int64, c audit.Contesto) (int, error)
	// Le consegne rimaste aperte dai giorni scorsi (D-188, slice 195, consegne.go).
	ConsegneRimasteAperte(ctx context.Context) ([]buste.ConsegnaInRaccolta, error)
	RiprendiConsegna(ctx context.Context, id int64) error
	SvuotaConsegna(ctx context.Context, id int64) (int, error)
	// Lo storico delle consegne e i giri sulla scheda (slice 082, storico.go).
	RegistraStorico(ctx context.Context, chiavi []string, c audit.Contesto) error
	StoricoConsegne(ctx context.Context, f buste.FiltriStorico) (buste.Storico, error)
	RegistraDettaglioStorico(ctx context.Context, id int64, c audit.Contesto) error
	DettaglioStorico(ctx context.Context, id int64) (buste.DettaglioStorico, error)
	EliminaDalloStorico(ctx context.Context, id int64, c audit.Contesto) (int64, error)
	SganciaDalloStorico(ctx context.Context, consegna, busta int64, c audit.Contesto) error
	GiriDellArtigiano(ctx context.Context, id int64) ([]buste.Giro, error)
	// I solleciti all'artigiano (slice 083, solleciti.go).
	SollecitiPendenti(ctx context.Context, giorni string) (buste.Solleciti, error)
	ContaSollecitiPendenti(ctx context.Context) (int64, error)
	RegistraVistaSolleciti(ctx context.Context, giorni int64, quante int, c audit.Contesto) error
	RegistraSollecito(ctx context.Context, artigiano int64, giorni string, c audit.Contesto) (buste.GruppoSolleciti, error)
	SollecitiDellaBusta(ctx context.Context, id int64) ([]buste.SollecitoDellaBusta, error)
	// Le stampe della consegna (slice 078, consegne_stampe.go).
	EtichetteDellaConsegna(ctx context.Context, consegna int64, c audit.Contesto, fai func([]buste.DatiEtichetta) ([]byte, error)) ([]byte, error)
	EtichetteDaStampare(ctx context.Context, consegna int64, fai func([]buste.DatiEtichetta) ([]byte, error)) ([]byte, []int64, error)
	StampaConsegnaAccettata(ctx context.Context, consegna int64, stampate []int64, coda, lavoro string, c audit.Contesto) (int, error)
	StampaConsegnaNonConfermata(ctx context.Context, consegna int64, stampate []int64, coda, lavoro string, c audit.Contesto) error
	// Il rientro dall'artigiano dalla scheda (slice 080, rientro.go).
	RientraDallArtigiano(ctx context.Context, id int64, esito, nota string, c audit.Contesto) (buste.Rientro, error)
}

// campiBusta sono i campi del modulo (@intake_fields), con il nome di repair[…].
// bag_number non c'è (D-64, slice 053): il numero interno non si sceglie più dal modulo.
var campiBusta = []string{"customer_name", "customer_phone", "oreficeria_id", "artisan_id",
	"accepted_on", "expected_on", "description", "public_notes", "internal_notes", "estimate_euros", "compro_oro", "qr_code"}

// campoDelDominio dà il campo del modulo di ogni errore dei campi del dominio (buste.Campi).
var campoDelDominio = map[string]string{
	"data_accettazione": "accepted_on", "data_prevista": "expected_on",
	"descrizione": "description", "preventivo": "estimate_euros",
}

// opzione è una voce di un menu del modulo.
type opzione struct {
	Valore, Etichetta string
	Scelta            bool
}

// datiNuova è quello che la pagina riceve.
type datiNuova struct {
	Valori    map[string]string   // i valori dei campi, per nome
	Errori    map[string][]string // gli errori sotto i campi, per nome
	CompraOro bool                // la spunta è segnata
	AvvisoQR  bool                // l'avviso del QR mancante è già stato dato (qr_warned)
	// MostraAvvisoQR: l'avviso del QR mancante si vede. Non insieme all'avviso delle gemelle, che
	// vuole un QR (review della 053): lì resta solo il campo nascosto qr_avvisato.
	MostraAvvisoQR bool
	Gemelle        *avvisoGemelle // l'avviso dell'etichetta già su una busta aperta (D-64)
	// GemelleAvvisate è il codice già avvisato (gemelle_avvisate), che il modulo rimanda: quello
	// dell'avviso appena dato, o quello arrivato, così un errore dei campi non fa ripetere l'avviso.
	GemelleAvvisate string
	// Forma è l'avviso del codice simile a un'etichetta ma non riconosciuto (slice 055d): il codice
	// com'è da salvare. FormaAvvisata è il codice già avvisato (forma_avvisata), che il modulo
	// rimanda come GemelleAvvisate.
	Forma         string
	FormaAvvisata string
	Invio         string    // l'identificativo monouso dell'invio (esiti.go)
	Chiave        string    // la chiave del modulo per le foto scelte prima (RIP-H-40)
	Oreficerie    []opzione // vuoto: niente menu «Oreficeria cliente»
	Artigiani     []opzione
	Bottega       string // il nome del negozio per l'intestazione della bottega (shop_header/1)
	// Assistito è assist_ai? (slice 108, dettato.go): l'estrazione è configurata, si vede il riquadro
	// «1 · Incolla il testo dettato» al posto di «🔒 Dettato AI» e il modulo è «Inserimento manuale senza AI».
	Assistito bool
	Dettato   datiDettato // la casella del dettato e il messaggio sotto (assist_text, assist_status)
	Aperto    bool        // il modulo è aperto (intake_open?)
	// Microfono è assist_stt? (slice 110, dettato.go): con la trascrizione configurata il riquadro del dettato ha
	// «🎤 Detta a voce» e il campo della clip.
	Microfono bool
	// ChiediFoto (D-117, slice 133): la busta si salverebbe ma non ha foto: la pagina chiede «Questa riparazione non
	// ha foto. Vuoi salvarla lo stesso?» con «Aggiungi foto» e «Salva senza foto». SenzaFoto: la risposta «Salva
	// senza foto» è già data (campo nascosto senza_foto), così un altro avviso o un errore dei campi non la richiede.
	ChiediFoto, SenzaFoto bool
}

// MostraDettato: il riquadro del dettato si vede con l'estrazione configurata, o per dire il rifiuto di
// un'estrazione chiesta da una pagina di prima (configurazione tolta nel frattempo).
func (d datiNuova) MostraDettato() bool { return d.Assistito || d.Dettato.Stato != "" }

// avvisoGemelle è l'avviso dell'etichetta già usata da buste aperte (D-64, slice 053): il codice
// risolto, che il modulo rimanda in gemelle_avvisate, e le buste come «Cliente (0045/26)».
type avvisoGemelle struct {
	Codice string
	Buste  string // «Cliente A (0046/26) e Cliente B (0046/26)»
	Più    bool   // più di una: «dalle buste aperte»
}

// nuovoAvvisoGemelle scrive l'avviso delle gemelle aperte g.
func nuovoAvvisoGemelle(g *buste.GemelleAperte) *avvisoGemelle {
	nomi := make([]string, 0, len(g.Righe))
	for _, r := range g.Righe {
		n, _ := r.NumeroVisibile()
		nomi = append(nomi, r.NomeCliente+" ("+n+")")
	}
	testo := nomi[len(nomi)-1]
	if len(nomi) > 1 {
		testo = strings.Join(nomi[:len(nomi)-1], ", ") + " e " + testo
	}
	return &avvisoGemelle{Codice: g.Codice, Buste: testo, Più: len(nomi) > 1}
}

// bottega è il nome del negozio dell'intestazione della bottega (conBottega): lo standalone disegna
// shop_header/1 anche su «Nuova riparazione».
func (d datiNuova) bottega() string { return d.Bottega }

// moduloNuova prepara la pagina con i valori dati; nei menu è segnata la voce del valore solo se
// il valore c'è (segnati), come options_for_select con un valore nil.
func (f *facciaWeb) moduloNuova(ctx context.Context, valori map[string]string, segnati map[string]bool, invio, chiave string) (datiNuova, error) {
	s, err := f.buste.Scelte(ctx)
	if err != nil {
		return datiNuova{}, err
	}
	assistito, err := f.dettatoConfigurato(ctx)
	if err != nil {
		return datiNuova{}, err
	}
	microfono, err := f.microfonoConfigurato(ctx, assistito)
	if err != nil {
		return datiNuova{}, err
	}
	d := datiNuova{Valori: valori, Errori: map[string][]string{}, CompraOro: valori["compro_oro"] == "true", Invio: invio, Chiave: chiave, Bottega: s.NomeNegozio,
		Assistito: assistito, Aperto: !assistito, Microfono: microfono}
	if len(s.Oreficerie) > 0 {
		d.Oreficerie = opzioni("— Diretta "+s.NomeNegozio, s.Oreficerie, valori["oreficeria_id"], segnati["oreficeria_id"])
	}
	d.Artigiani = opzioni("— Nessuno —", s.Artigiani, valori["artisan_id"], segnati["artisan_id"])
	return d, nil
}

// opzioni è options_for_select: la prima voce vuota, poi le voci; se segna, è segnata quella
// uguale al valore, anche la vuota.
func opzioni(prima string, voci []buste.Voce, valore string, segna bool) []opzione {
	o := []opzione{{Valore: "", Etichetta: prima}}
	for _, v := range voci {
		o = append(o, opzione{Valore: strconv.FormatInt(v.ID, 10), Etichetta: v.Nome})
	}
	if segna {
		for i := range o {
			o[i].Scelta = o[i].Valore == valore
		}
	}
	return o
}

// reInvio è la forma dell'identificativo di un invio (casuale(): 22 caratteri base64url).
var reInvio = regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)

// risolto è il valore di un menu come lo rimostra il changeset dopo la creazione: l'id risolto
// (nil per la voce vuota) e se c'è.
func risolto(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return s, true
	}
	return strconv.FormatInt(n, 10), true
}

// reConteggio è un intero senza spazi, con il segno + facoltativo (Integer.parse/1 con il resto
// vuoto, senza il segno meno, che non è mai positivo).
var reConteggio = regexp.MustCompile(`^\+?[0-9]+$`)

// fotoScelte è intake_photo_count/1 > 0: il browser dice di avere delle foto per questa busta. Un
// intero di qualunque grandezza vale, come in Elixir.
func fotoScelte(s string) bool {
	return reConteggio.MatchString(s) && strings.Trim(strings.TrimPrefix(s, "+"), "0") != ""
}

// paginaNuova è GET /nuova: il modulo vuoto con la data di oggi in negozio (repair_form/0, senza il
// numero proposto: D-64).
func (f *facciaWeb) paginaNuova(w http.ResponseWriter, r *http.Request) {
	d, err := f.moduloNuova(r.Context(), map[string]string{"accepted_on": clock.Oggi(f.orologio).String()}, nil, casuale(), casuale())
	if err != nil {
		f.letturaNonRiuscita(r, "modulo della nuova busta non letto", "tipo", err)
		Errore(w, r)
		return
	}
	f.mostraCon(w, r, "nuova", http.StatusOK, "", d)
}

// generaBusta è POST /nuova (l'evento save_repair).
// moduloMandato è il modulo della busta come arriva in un POST: i campi repair[…] (e quali sono
// arrivati), gli avvisi già dati, l'identificativo dell'invio e la chiave delle foto. Lo leggono
// «Genera busta» e «✦ Estrai con AI» (dettato.go), che ridisegna il modulo com'era se l'estrazione non
// riesce.
type moduloMandato struct {
	valori                         map[string]string
	inviati                        map[string]bool
	avvisato                       bool
	gemelleAvvisate, formaAvvisata string
	invio, chiave                  string
	// senzaFoto: «Salva senza foto» (D-117), dal pulsante della domanda o dal campo nascosto che la ricorda.
	senzaFoto bool
}

func leggiModuloMandato(r *http.Request) moduloMandato {
	m := moduloMandato{valori: map[string]string{}, inviati: map[string]bool{}}
	for _, c := range campiBusta {
		m.valori[c], m.inviati[c] = ultimo(r, "repair["+c+"]")
		if campiConRighe[c] {
			m.valori[c] = aCapoUnix(m.valori[c]) // a_capo.go
		}
	}
	m.avvisato = r.PostForm.Get("qr_avvisato") == "1"
	m.senzaFoto = r.PostForm.Get(campoSenzaFoto) == "1"
	m.gemelleAvvisate, _ = ultimo(r, "gemelle_avvisate")
	m.formaAvvisata, _ = ultimo(r, "forma_avvisata")
	m.invio, _ = ultimo(r, "invio")
	if !reInvio.MatchString(m.invio) {
		m.invio = casuale() // un modulo senza identificativo: da qui in poi ne ha uno
	}
	// La chiave del modulo (intake_key dello standalone): resta finché il modulo non è salvato. Una
	// chiave mancante o mandata male non si ripete: il modulo ne ha una nuova, e il browser toglie le
	// foto scelte sotto quella di prima.
	m.chiave, _ = ultimo(r, "intake_key")
	if !reInvio.MatchString(m.chiave) {
		m.chiave = casuale()
	}
	return m
}

// La domanda della busta senza foto (D-117, slice 133, solo Go; lo standalone salva senza chiedere). Una busta nuova
// che il browser dice senza foto (intake_photos assente o 0: anche ogni modulo senza JavaScript, dove le foto prima
// del salvataggio non si scelgono) e senza la risposta senza_foto=1 non si crea: Crea fa tutti i suoi controlli e,
// se la busta si salverebbe, dà buste.ErrSenzaFoto e annulla la transazione; la pagina torna con tutto quello che
// era scritto e la domanda. «Salva senza foto» manda di nuovo il modulo con senza_foto=1 (lo stesso invio: un
// doppio tocco resta una busta sola); «Aggiungi foto» con JavaScript chiude la domanda e porta alle foto, senza
// JavaScript manda il modulo con aggiungi_foto=1, che lo ridisegna com'è senza salvare. I due pulsanti stanno dopo il
// modulo (attributo form): «Genera busta» resta il primo, quello di Invio. Solo la creazione: la modifica di una
// scheda non chiede niente.
const (
	campoSenzaFoto    = "senza_foto"
	campoAggiungiFoto = "aggiungi_foto"
)

func (f *facciaWeb) generaBusta(w http.ResponseWriter, r *http.Request) {
	m := leggiModuloMandato(r)
	valori, inviati, avvisato := m.valori, m.inviati, m.avvisato
	gemelleAvvisate, formaAvvisata, invio, chiave := m.gemelleAvvisate, m.formaAvvisata, m.invio, m.chiave
	conteggio, _ := ultimo(r, "intake_photos")
	var gemelle *avvisoGemelle
	forma := ""
	chiediFoto := false
	aggiungiFoto := r.PostForm.Get(campoAggiungiFoto) == "1"
	ridisegna := func(errore string, errori map[string][]string, avviso bool, segnati map[string]bool) {
		d, err := f.moduloNuova(r.Context(), valori, segnati, invio, chiave)
		if err != nil {
			Errore(w, r)
			return
		}
		d.AvvisoQR, d.Gemelle, d.GemelleAvvisate = avviso, gemelle, gemelleAvvisate
		d.ChiediFoto, d.SenzaFoto = chiediFoto, m.senzaFoto
		d.Aperto = true // «Genera busta» sta nel modulo: era aperto
		// La casella del dettato resta com'era (assist_text dello standalone): app.js la copia nel modulo.
		testo, _ := ultimo(r, "assist[text]")
		d.Dettato.Testo = aCapoUnix(testo)
		// La domanda delle foto e «Aggiungi foto» vengono dopo l'avviso del QR, già risposto (qr_avvisato resta): il
		// suo testo e «Genera busta senza QR» non si ripetono (D-117).
		d.MostraAvvisoQR = avviso && gemelle == nil && forma == "" && !chiediFoto && !aggiungiFoto
		if gemelle != nil {
			d.GemelleAvvisate = gemelle.Codice
		}
		d.Forma, d.FormaAvvisata = forma, formaAvvisata
		if forma != "" {
			d.FormaAvvisata = forma
		}
		if errori != nil {
			d.Errori = errori
		}
		f.mostraCon(w, r, "nuova", http.StatusOK, errore, d)
	}
	// «Aggiungi foto» senza JavaScript (D-117): il modulo torna com'è, niente si salva.
	if aggiungiFoto {
		ridisegna("", nil, avvisato, inviati)
		return
	}
	// Repair.blank_qr?/1: un QR vuoto o di soli spazi chiede una volta, senza salvare né validare.
	if strings.TrimSpace(valori["qr_code"]) == "" && !avvisato {
		ridisegna("", nil, true, inviati)
		return
	}
	// Lo stesso invio una seconda volta (anche insieme alla prima) non crea un'altra busta: aspetta
	// la prima e porta al suo esito.
	st := statoDi(r)
	a, primo := f.esiti.prenota(invio, st.dati.Utente, st.dati.Nonce)
	for !primo {
		esito, err := f.esiti.aspetta(r.Context(), a)
		if err != nil {
			Errore(w, r) // il client se n'è andato
			return
		}
		if esito != "" {
			f.vaiA(w, r, "/?esito="+esito)
			return
		}
		a, primo = f.esiti.prenota(invio, st.dati.Utente, st.dati.Nonce)
	}
	esito := ""
	defer func() { f.esiti.chiudi(a, esito) }() // anche con un panic: chi aspetta non resta appeso
	// La cattura del «Dettato AI» di questa pagina, se c'è (raccolta.go, slice 113): presa adesso, rimessa se la busta
	// non si salva.
	cattura, scade := f.catture.prendi(st.dati.Utente, st.dati.Nonce, chiave)
	salvata := false
	defer func() { // anche con un panic di Crea: la cattura torna alla pagina
		if !salvata {
			f.catture.rimetti(st.dati.Utente, st.dati.Nonce, chiave, cattura, scade)
		}
	}()
	creata, err := f.buste.Crea(r.Context(), buste.Accettazione{
		NomeCliente: valori["customer_name"], TelefonoCliente: valori["customer_phone"],
		OreficeriaID: valori["oreficeria_id"], ArtigianoID: valori["artisan_id"], // Numero vuoto: il contatore (D-64)
		DataAccettazione: valori["accepted_on"], DataPrevista: valori["expected_on"], Descrizione: valori["description"],
		NotePubbliche: valori["public_notes"], NoteInterne: valori["internal_notes"], Preventivo: valori["estimate_euros"],
		CompraOro: valori["compro_oro"], CodiceQR: valori["qr_code"], GemelleConfermate: gemelleAvvisate,
		FormaConfermata: formaAvvisata, Dettato: cattura,
		FotoDaConfermare: !f.demo && !fotoScelte(conteggio) && !m.senzaFoto, // D-117; nella demo le foto non si caricano
	}, contestoDi(r))
	salvata = err == nil
	if salvata && creata.Raccolta == buste.RaccoltaNonScritta {
		f.registro.Error("dettato: riga della raccolta non scritta") // la busta è salvata; mai il contenuto
	}
	var rifiutati *buste.CampiRifiutati
	var gemelleAperte *buste.GemelleAperte
	var formaStrana *buste.FormaNonRiconosciuta
	var rifiuto buste.Rifiuto
	switch {
	case err == nil:
		l := f.linkPubblico(creata.Token, creata.OreficeriaID != nil)       // Oreficeria.is_b2b/1
		visibile, _ := buste.NumeroVisibile(creata.CodiceQR, creata.Numero) // D-64
		e := esitoBusta{Numero: visibile, Link: l}
		if fotoScelte(conteggio) {
			// push_intake_photos/3: la busta e la chiave del modulo salvato, solo con delle foto.
			e.Foto = &fotoDaMandare{ID: creata.ID, Numero: visibile, Chiave: chiave}
		}
		esito = f.esiti.metti(st.dati.Utente, st.dati.Nonce, e)
		f.vaiA(w, r, "/?esito="+esito)
	case errors.Is(err, buste.ErrSenzaFoto):
		// La busta si salverebbe ma non ha foto (D-117): si chiede, con il modulo com'è.
		chiediFoto = true
		ridisegna("", nil, avvisato, inviati)
	case errors.As(err, &formaStrana):
		// Un codice simile a un'etichetta ma non riconosciuto (slice 055d): si avvisa una volta.
		forma = formaStrana.Codice
		ridisegna("", nil, avvisato, inviati)
	case errors.As(err, &gemelleAperte):
		// L'etichetta è già su una busta aperta (D-64): si avvisa una volta, con il modulo com'è.
		gemelle = nuovoAvvisoGemelle(gemelleAperte)
		ridisegna("", nil, avvisato, inviati)
	case errors.As(err, &rifiutati):
		// Il changeset dello standalone porta i valori risolti dalla creazione (protected_attrs):
		// oreficeria e artigiano come id (nil la voce vuota), compro oro come booleano. Gli errori si
		// vedono solo per i campi arrivati (used_input?/1). Il numero non è più un campo (D-64): un
		// suo errore (il contatore dietro a un numero già usato) va in cima alla pagina.
		segnati := map[string]bool{}
		for _, c := range []string{"oreficeria_id", "artisan_id"} {
			valori[c], segnati[c] = risolto(valori[c])
		}
		if buste.CompraOroDalModulo(valori["compro_oro"]) {
			valori["compro_oro"] = "true"
		} else {
			valori["compro_oro"] = "false"
		}
		errori := map[string][]string{}
		for k, mm := range rifiutati.Campi {
			if c, ok := campoDelDominio[k]; ok && inviati[c] {
				errori[c] = mm
			}
		}
		ridisegna(strings.Join(rifiutati.Campi["numero"], " "), errori, avvisato, segnati)
	case errors.As(err, &rifiuto):
		ridisegna(string(rifiuto), nil, avvisato, inviati)
	default:
		f.registro.Error("busta non salvata")
		ridisegna(buste.MessaggioNonSalvata, nil, avvisato, inviati)
	}
}
