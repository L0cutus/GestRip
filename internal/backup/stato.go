package backup

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// Lo stato dei backup per la pagina Impostazioni → Backup e per il banner rosso del titolare (slice 126, T5.2,
// tema E, risposta H del piano: «banner rosso solo per il titolare finché il problema resta»). Gli avvisi su
// Telegram ed email sono della 127: useranno gli stessi Problemi (il Codice dice quale problema nasce, resta o si
// risolve).
//
// Lo stato si legge con poche righe di database (storico delle esecuzioni, registro dei backup, registro delle
// prove) e i controlli della chiavetta della 123 (stat, statfs, access, /sys e i montaggi di /proc): niente
// che legga o scriva file sulla chiavetta, niente ricalcolo degli archivi.

// EtaMassimaBackup è l'età oltre la quale l'ultimo backup buono accende l'allarme (risposta H, la stessa regola
// del controllo di otto-vps: «più di 26 ore»): un giorno e due ore di margine per il recupero e i tentativi.
const EtaMassimaBackup = 26 * time.Hour

// QuantiNelloStato sono quante esecuzioni e quante righe del registro la pagina mostra.
const QuantiNelloStato = 10

// I codici dei problemi (Problema.Codice): fissi, li useranno gli avvisi della 127.
const (
	ProblemaNonConfigurato = "non_configurato"
	ProblemaChiavetta      = "chiavetta"
	ProblemaBackupFallito  = "backup_fallito"
	ProblemaBackupVecchio  = "backup_vecchio"
	ProblemaOrologio       = "orologio"
	ProblemaProvaFallita   = "prova_fallita"
	ProblemaProvaMancante  = "prova_mancante"
	ProblemaMediaRovinati  = "media_rovinati"
	// ProblemaDatabaseRovinato: un controllo l'ha trovato rovinato e nessuno dopo l'ha trovato intero (slice 288). Sempre con questo codice,
	// anche se l'ultimo backup si è fermato per questo: se cambiasse, gli avvisi direbbero che si è risolto.
	ProblemaDatabaseRovinato = "database_rovinato"
	// ProblemaRemoto: l'ultima copia remota (128) non è riuscita, o la sua configurazione non si legge.
	ProblemaRemoto = "remoto"
	// ProblemaRemotoVecchio: nessuna copia remota riuscita da più di 26 ore (da quando è configurata, se mai una).
	ProblemaRemotoVecchio = "remoto_vecchio"
	// ProblemaProvaRemotaFallita: l'ultima prova mensile della copia remota (129c, download e verifica) non è riuscita.
	ProblemaProvaRemotaFallita = "prova_remota_fallita"
	// ProblemaProvaRemotaMancante: nessuna prova della copia remota da più di EtaMassimaProvaRemota (da quando la copia
	// è configurata, se mai una).
	ProblemaProvaRemotaMancante = "prova_remota_mancante"
)

// Problema è una condizione dell'allarme: Testo dice al titolare cosa succede e cosa fare, senza percorsi né chiavi.
type Problema struct {
	Codice, Testo string
}

// Stato è quello che serve alla pagina e al banner. Gli istanti sono UTC.
type Stato struct {
	Adesso       time.Time
	Configurato  bool      // il file di configurazione del PC dice dov'è la chiavetta
	InCorso      time.Time // Notturno.InCorso all'inizio della lettura: solo per la pagina (ProblemiDellaPagina)
	LavoroSpento bool      // serve è partito con -senza-lavori-automatici: niente backup notturno né prova (Allarme)
	Chiavetta    error     // l'esito dei controlli della chiavetta (nil: risponde); solo se Configurato
	Ora          time.Duration
	DaFare       bool      // il backup del turno di adesso è da fare (o da ritentare): parte al prossimo giro
	Prossimo     time.Time // la prossima ora del backup notturno dopo Adesso
	Esecuzioni   []Esecuzione
	Verifiche    []db.RigaRegistroBackup
	// UltimoBackup è l'ultimo backup verificato sulla chiavetta (quello di D-11 e della prova), se CeBackup.
	UltimoBackup db.ArchivioRegistrato
	CeBackup     bool
	PrimoBackup  time.Time // l'ora di cattura del primo backup verificato sulla chiavetta, zero senza
	PiuAvanti    time.Time // l'istante più avanti del registro dei backup (nota 8(a)), zero senza righe
	Prova        db.ProvaRipristino
	CeProva      bool
	Rovinati     int      // i media rovinati dell'ultimo backup verificato sulla chiavetta (D-116)
	NomiRovinati []string // i primi db.MaxNomiRovinati
	// DatabaseRovinato è Notturno.DatabaseRovinato.
	DatabaseRovinato bool
	// La copia remota (128): configurata (la riga c'è, anche illeggibile: ErrRemoto), da quando, l'ultima copia
	// (CeCopia) e l'ultima riuscita, ok o avviso (CeCopiaBuona).
	Remoto       bool
	ErrRemoto    error
	RemotoDal    time.Time
	UltimaCopia  db.CopiaRemota
	CeCopia      bool
	CopiaBuona   db.CopiaRemota
	CeCopiaBuona bool
	// L'ultima prova mensile della copia remota (129c), automatica o a mano.
	ProvaRemota   db.ProvaRemota
	CeProvaRemota bool
}

// ConLavoroSpento dice al backup che serve non fa girare il lavoro notturno (-senza-lavori-automatici: sviluppo e
// banco, mai sull'apparecchio). Va chiamata prima che le facce partano.
func (n *Notturno) ConLavoroSpento() *Notturno {
	n.lavoroSpento = true
	return n
}

// ControllaChiavetta verifica montaggio, scrittura e separazione dei dischi fisici
// da quelli dei dati senza aprire la chiavetta né prenderne il lucchetto.
func ControllaChiavetta(cartella, dati string) error {
	_, err := controllaChiavetta(sistemaMontaggi, cartella, dati)
	return err
}

// Stato legge lo stato dei backup adesso. Con un errore di lettura Stato ha almeno Adesso, Configurato e
// LavoroSpento.
func (n *Notturno) Stato(ctx context.Context) (Stato, error) {
	// InCorso prima dello storico: se il backup finisce durante la lettura la pagina dice ancora «in corso» e si rilegge.
	s := Stato{InCorso: n.InCorso(), Adesso: n.o.Adesso(), Configurato: n.Configurato(), LavoroSpento: n.lavoroSpento}
	ora, err := n.Ora(ctx)
	if err != nil {
		return s, fmt.Errorf("backup: ora del backup: %w", err)
	}
	s.Ora, s.Prossimo = ora, ProssimoGiro(s.Adesso, ora)
	if s.Configurato {
		s.Chiavetta = ControllaChiavetta(n.chiavetta, n.dati)
		if s.DaFare, err = n.dovuto(ctx, s.Adesso, ora); err != nil {
			return s, fmt.Errorf("backup: turno di adesso: %w", err)
		}
	}
	if s.Esecuzioni, err = n.Storico(ctx, QuantiNelloStato); err != nil {
		return s, fmt.Errorf("backup: storico delle esecuzioni: %w", err)
	}
	s.Esecuzioni, s.DatabaseRovinato = n.conRovinato(s.Esecuzioni), n.DatabaseRovinato()
	if s.Verifiche, err = db.UltimeVerificheBackup(ctx, n.d.Lettura, QuantiNelloStato); err != nil {
		return s, err
	}
	if s.UltimoBackup, s.CeBackup, err = db.UltimoVerificatoSullaChiavetta(ctx, n.d.Lettura); err != nil {
		return s, err
	}
	if s.PrimoBackup, s.PiuAvanti, err = db.IstantiRegistroBackup(ctx, n.d.Lettura); err != nil {
		return s, err
	}
	if s.Prova, s.CeProva, err = db.UltimaProvaRipristino(ctx, n.d.Lettura); err != nil {
		return s, err
	}
	if s.Rovinati, s.NomiRovinati, err = db.MediaRovinati(ctx, n.d.Lettura); err != nil {
		return s, err
	}
	var errLettura error
	_, s.RemotoDal, s.Remoto, errLettura = LeggiConfigRemota(ctx, n.d.Lettura)
	switch {
	case s.Remoto:
		s.ErrRemoto = errLettura // la riga c'è ma non vale: è un problema, non uno stato illeggibile
	case errLettura != nil:
		return s, errLettura
	}
	if s.UltimaCopia, s.CeCopia, err = db.UltimaCopiaRemota(ctx, n.d.Lettura); err != nil {
		return s, err
	}
	if s.CopiaBuona, s.CeCopiaBuona, err = db.UltimaCopiaRemotaRiuscita(ctx, n.d.Lettura); err != nil {
		return s, err
	}
	if s.ProvaRemota, s.CeProvaRemota, err = db.UltimaProvaRemota(ctx, n.d.Lettura); err != nil {
		return s, err
	}
	return s, nil
}

// ProssimoGiro è la prima ora del backup (ora del muro di Roma) dopo adesso: oggi se non è ancora passata,
// altrimenti domani; con l'ora che viene due volte, la prima. Il giorno in cui alle 02:00 si salta alle 03:00,
// un'ora fra le 02:00 e le 03:00 la dice spostata in avanti di un'ora (time.Date), mentre Turno la raggiunge alle
// 03:00: è solo l'indicazione della pagina, il calendario vero è Turno.
func ProssimoGiro(adesso time.Time, ora time.Duration) time.Time {
	loc := clock.Locale(adesso)
	h, m, sec := int(ora/time.Hour), int(ora%time.Hour/time.Minute), int(ora%time.Minute/time.Second)
	for i := range 3 {
		t := time.Date(loc.Year(), loc.Month(), loc.Day()+i, h, m, sec, 0, clock.Roma)
		// Con le 02:30 che vengono due volte (ritorno all'ora solare) il backup parte alla prima.
		if prima := t.Add(-time.Hour); clock.Locale(prima).Format(time.TimeOnly) == clock.Locale(t).Format(time.TimeOnly) && prima.After(adesso) {
			t = prima
		}
		if t.After(adesso) {
			return t.UTC()
		}
	}
	return time.Time{}
}

// Problemi sono le condizioni dell'allarme di adesso, nell'ordine in cui la pagina e il banner le mostrano. Senza
// configurazione c'è solo quella: le altre (nessun backup, nessuna prova) ne sarebbero solo la conseguenza.
func (s Stato) Problemi() []Problema {
	if !s.Configurato {
		return []Problema{{ProblemaNonConfigurato, "Il backup automatico non è configurato: i dati del negozio non " +
			"vengono copiati da nessuna parte. Chiedi a chi ti aiuta con GestRip di configurare la chiavetta dei backup."}}
	}
	var v []Problema
	if s.Chiavetta != nil {
		v = append(v, Problema{ProblemaChiavetta, testoChiavetta(s.Chiavetta)})
	}
	fermato := len(s.Esecuzioni) > 0 && s.Esecuzioni[0].Errore == TestoRovinato
	rovinato := s.DatabaseRovinato || fermato
	if rovinato {
		v = append(v, Problema{ProblemaDatabaseRovinato, TestoRovinato})
	}
	if len(s.Esecuzioni) > 0 && s.Esecuzioni[0].Esito == EsitoFallito && !fermato {
		// Se il problema del disco è ancora presente, il banner lo dice già sopra.
		motivo := "Il motivo è nella pagina Backup: sistemato il problema, premi «Esegui adesso»."
		if s.Chiavetta == nil && motivoDiscoNelloStorico(s.Esecuzioni[0].Errore) {
			motivo = s.Esecuzioni[0].Errore
		} else if m := reDiPrima.FindStringSubmatch(s.Esecuzioni[0].Errore); m != nil {
			motivo = "La chiavetta dei backup è piena. " + m[1] // slice 271
		}
		v = append(v, Problema{ProblemaBackupFallito, "L'ultimo backup (" + clock.Timbro(s.Esecuzioni[0].IniziatoIl) +
			") non è riuscito. " + motivo})
	}
	switch vecchio := s.Adesso.Sub(s.UltimoBackup.CatturatoIl) > EtaMassimaBackup; {
	// Con il database rovinato solo il fatto: il backup non può riuscire, e il consiglio è già quello del problema sopra.
	case !s.CeBackup && rovinato:
		v = append(v, Problema{ProblemaBackupVecchio, "Sulla chiavetta non c'è ancora nessun backup buono."})
	case vecchio && rovinato:
		v = append(v, Problema{ProblemaBackupVecchio, "L'ultimo backup buono è del " + clock.Timbro(s.UltimoBackup.CatturatoIl) + "."})
	case !s.CeBackup:
		v = append(v, Problema{ProblemaBackupVecchio, "Sulla chiavetta non c'è ancora nessun backup buono. " +
			"Controlla la chiavetta e premi «Esegui adesso» nella pagina Backup."})
	case vecchio:
		v = append(v, Problema{ProblemaBackupVecchio, "L'ultimo backup buono è del " + clock.Timbro(s.UltimoBackup.CatturatoIl) +
			": più di 26 ore fa. Controlla che il PC resti acceso la notte e che la chiavetta sia inserita, " +
			"poi premi «Esegui adesso» nella pagina Backup."})
	}
	if s.PiuAvanti.After(s.Adesso) {
		v = append(v, Problema{ProblemaOrologio, "Nel registro dei backup c'è un'ora nel futuro (" + clock.Timbro(s.PiuAvanti) +
			"): l'orologio del PC è andato avanti e poi è stato corretto, o è sbagliato adesso. Controlla data e " +
			"ora del PC. Finché l'orologio non arriva a quell'ora, le cancellazioni che aspettano un backup " +
			"verificato restano ferme: se manca molto, chiedi assistenza."})
	}
	switch {
	case s.CeProva && !s.Prova.Riuscita:
		v = append(v, Problema{ProblemaProvaFallita, "L'ultima prova di ripristino (" + clock.Timbro(s.Prova.FinitoIl) +
			") non è riuscita: in caso di guasto il backup potrebbe non bastare. Il motivo è nella pagina Backup; " +
			"fai controllare la chiavetta. La prova si ripete da sola la domenica notte."})
	case s.CeProva && s.Adesso.Sub(s.Prova.FinitoIl) > EtaMassimaProva,
		!s.CeProva && s.CeBackup && !s.PrimoBackup.IsZero() && s.Adesso.Sub(s.PrimoBackup) > EtaMassimaProva:
		v = append(v, Problema{ProblemaProvaMancante, "La prova di ripristino settimanale non si fa da più di 8 giorni. " +
			"Controlla che il PC resti acceso la notte fra sabato e domenica."})
	}
	if s.Rovinati > 0 {
		cosa := strconv.Itoa(s.Rovinati) + " foto o file rovinati"
		if s.Rovinati == 1 {
			cosa = "1 foto o file rovinato"
		}
		v = append(v, Problema{ProblemaMediaRovinati, "L'ultimo backup ha trovato " + cosa + " sul disco del PC: " +
			"il backup vale lo stesso, ma quei file non sono più quelli salvati. Fai controllare il disco dall'assistenza."})
	}
	return append(v, s.problemiRemoto(v)...)
}

// problemiRemoto sono i problemi della copia remota (128), solo se è configurata: l'ultima copia non riuscita (o la
// configurazione illeggibile) e nessuna copia riuscita da più di 26 ore; dalla 129c la prova mensile non riuscita o
// mancante (problemiProvaRemota).
func (s Stato) problemiRemoto(chiavetta []Problema) []Problema {
	if !s.Remoto {
		return nil
	}
	var v []Problema
	switch {
	case s.ErrRemoto != nil:
		v = append(v, Problema{ProblemaRemoto, testoRemoto(CodiceRemotoConfigurazione, time.Time{})})
	case s.CeCopia && s.UltimaCopia.Esito == db.EsitoCopiaFallita:
		v = append(v, Problema{ProblemaRemoto, testoRemoto(s.UltimaCopia.Codice, s.UltimaCopia.IniziatoIl)})
	}
	v = append(v, s.remotoVecchio(chiavetta)...)
	return append(v, s.problemiProvaRemota()...)
}

// remotoVecchio è «nessuna copia remota riuscita da più di 26 ore». Tace se c'è già «backup vecchio» fra quelli della
// chiavetta: senza backup nuovi non ci sono copie nuove, il problema è quello.
func (s Stato) remotoVecchio(chiavetta []Problema) []Problema {
	for _, p := range chiavetta {
		if p.Codice == ProblemaBackupVecchio {
			return nil
		}
	}
	var v []Problema
	dal := s.RemotoDal
	if s.CeCopiaBuona {
		dal = s.CopiaBuona.IniziatoIl
	}
	if !dal.IsZero() && s.Adesso.Sub(dal) > EtaMassimaBackup {
		quando := "da quando è configurata"
		if s.CeCopiaBuona {
			quando = "dal " + clock.Timbro(dal)
		}
		v = append(v, Problema{ProblemaRemotoVecchio, "Nessuna copia dei backup fuori dal negozio (copia remota) è riuscita " +
			quando + ": più di 26 ore. Il backup sulla chiavetta c'è, ma se il PC e la chiavetta si perdono " +
			"insieme non resta niente. Controlla la connessione a internet e la pagina Backup."})
	}
	return v
}

// problemiProvaRemota sono i problemi della prova mensile della copia remota (129c): l'ultima prova (automatica o a
// mano) non riuscita, con il testo del suo codice; oppure nessuna prova da più di EtaMassimaProvaRemota (contati
// dalla configurazione se non ce n'è mai stata una: così configurarla non accende subito il banner), come «prova
// mancante» della settimanale (nota 10(c)). Testi senza host, utente né cartella.
func (s Stato) problemiProvaRemota() []Problema {
	switch {
	case s.CeProvaRemota && !s.ProvaRemota.Riuscita:
		return []Problema{{ProblemaProvaRemotaFallita, testoProvaRemota(s.ProvaRemota.Codice, s.ProvaRemota.FinitoIl)}}
	case s.CeProvaRemota && s.Adesso.Sub(s.ProvaRemota.FinitoIl) > EtaMassimaProvaRemota,
		!s.CeProvaRemota && !s.RemotoDal.IsZero() && s.Adesso.Sub(s.RemotoDal) > EtaMassimaProvaRemota:
		return []Problema{{ProblemaProvaRemotaMancante, "La prova mensile della copia fuori dal negozio (copia remota scaricata " +
			"e riaperta) non si fa da più di 36 giorni. Controlla che il PC resti acceso la notte fra sabato e la " +
			"prima domenica del mese e la connessione a internet."}}
	}
	return nil
}

// testoProvaRemota è il testo di una prova mensile della copia remota non riuscita, per il codice (fisso,
// db.CodiciProvaRemota): cosa è successo e cosa fare, mai l'host, l'utente, i percorsi o la chiave.
func testoProvaRemota(codice string, quando time.Time) string {
	inizio := "La prova mensile della copia dei backup fuori dal negozio (copia remota scaricata e riaperta) del " +
		clock.Timbro(quando) + " non è riuscita"
	perche := map[string]string{
		CodiceRemotoNessuna: "fra le copie fuori sede registrate non ce n'è una da provare. Controlla la pagina Backup: " +
			"la copia remota notturna deve riuscire.",
		CodiceRemotoVecchia: "l'ultima copia fuori sede ha più di 8 giorni: le copie notturne non riescono da tempo. " +
			"Controlla la connessione a internet e la pagina Backup.",
		CodiceRemotoOrologio: "l'ultima copia fuori sede ha un'ora nel futuro: controlla data e ora del PC.",
		CodiceRemotoAssente: "la copia fuori sede registrata non c'è più sul server: qualcuno l'ha tolta, o il server " +
			"l'ha persa. Chiedi assistenza.",
		CodiceRemotoControllo: "la copia sul server non è uguale al backup salvato: in caso di guasto non servirebbe. " +
			"Chiedi assistenza.",
		CodiceRemotoVerifica: "la copia sul server è rovinata e non si riapre: in caso di guasto non servirebbe. Chiedi " +
			"assistenza.",
		CodiceRemotoScaricamento: "il download si è interrotto (connessione a internet o server).",
		CodiceRemotoRete:         "il server non risponde (connessione a internet del negozio o server fermo).",
		CodiceRemotoSpazio:       "sul PC non c'è abbastanza spazio libero per scaricare la copia. Chiedi assistenza.",
		CodiceRemotoImpronta: "il server si è presentato con un'impronta diversa da quella configurata, e il PC " +
			"non si è collegato. Chiedi assistenza prima di cambiare la configurazione.",
		CodiceRemotoAccesso: "il server ha rifiutato la chiave del PC: controlla che la chiave pubblica sia " +
			"ancora nel pannello della Storage Box.",
		CodiceRemotoCartella:       "la cartella dei backup non c'è più sul server. Chiedi assistenza.",
		CodiceRemotoChiave:         "manca la chiave del PC per il server, o non si legge. Chiedi assistenza.",
		CodiceRemotoConfigurazione: "la configurazione della copia remota non si legge: va rifatta. Chiedi assistenza.",
	}[codice]
	if perche == "" {
		perche = "il motivo è nella pagina Backup. Chiedi assistenza se si ripete."
	}
	return inizio + ": " + perche + " La prova si rifà da sola la notte dopo, dopo il backup, finché non riesce. I " +
		"backup sulla chiavetta non cambiano."
}

// testoRemoto è il testo di una copia remota non riuscita per il codice (fisso, db.CodiciCopiaRemota): cosa è
// successo e cosa fare, mai l'host, i percorsi o la chiave.
func testoRemoto(codice string, quando time.Time) string {
	inizio := "La copia dei backup fuori dal negozio (copia remota) non è riuscita"
	if !quando.IsZero() {
		inizio = "La copia dei backup fuori dal negozio (copia remota) del " + clock.Timbro(quando) + " non è riuscita"
	}
	perche := map[string]string{
		CodiceRemotoConfigurazione: "la sua configurazione non si legge: va rifatta. Chiedi assistenza.",
		CodiceRemotoChiave:         "manca la chiave del PC per il server, o non si legge. Chiedi assistenza.",
		CodiceRemotoRete: "il server non risponde (connessione a internet del negozio o server fermo). Se si ripete " +
			"domani, controlla la connessione.",
		CodiceRemotoImpronta: "il server si è presentato con un'impronta diversa da quella configurata, e per sicurezza " +
			"il PC non gli ha mandato niente. Chiedi assistenza prima di cambiare la configurazione.",
		CodiceRemotoAccesso: "il server ha rifiutato la chiave del PC: controlla che la chiave pubblica sia " +
			"ancora nel pannello della Storage Box.",
		CodiceRemotoCartella: "la cartella dei backup non c'è più sul server. Chiedi assistenza.",
		CodiceRemotoSpazio:   "sul server non c'è spazio per il backup: aumenta lo spazio della Storage Box o chiedi assistenza.",
		CodiceRemotoEsistente: "sul server c'è già un file con il nome del nuovo backup e il PC non l'ha " +
			"sovrascritto. Chiedi assistenza.",
		CodiceRemotoCaricamento: "il caricamento si è interrotto (connessione o spazio sul server). Si riprova con il " +
			"backup della notte prossima.",
		CodiceRemotoControllo: "il file arrivato sul server non è uguale al backup e non conta come copia. Si riprova " +
			"con il backup della notte prossima.",
		CodiceRemotoRegistro: "la copia è sul server ma il registro dei backup non si è scritto. Chiedi assistenza.",
	}[codice]
	if perche == "" {
		perche = "il motivo è nella pagina Backup. Si riprova con il backup della notte prossima."
	}
	return inizio + ": " + perche + " Il backup sulla chiavetta non cambia."
}

// testoChiavetta è il problema della chiavetta in parole del titolare: assente (o non montata), presente ma non
// usabile, o un controllo che non riesce per un motivo dell'apparecchio (cartella dei dati, tabella dei montaggi):
// allora non dice che la chiavetta manca. Mai il percorso.
func testoChiavetta(err error) string {
	var r *rifiutoDisco
	if errors.As(err, &r) {
		return r.testo
	}
	switch {
	case errors.Is(err, ErrNonMontata), errors.Is(err, ErrDestinazione):
		return "La chiavetta dei backup non c'è o non risponde: controlla che sia inserita bene nel PC. " +
			"Finché non c'è, il backup non si fa."
	case errors.Is(err, ErrChiavettaSolaLettura):
		return "La chiavetta dei backup è inserita ma non si può scrivere (protetta o montata in sola lettura): " +
			"controllala e reinseriscila. Finché non si sistema, il backup non si fa."
	case errors.Is(err, ErrStessoDisco):
		return testoStessoDisco
	case errors.Is(err, ErrNonChiavetta):
		return testoNonChiavetta
	case errors.Is(err, ErrDiscoNonIdentificato):
		return testoDiscoNonIdentificato
	}
	return "Il controllo della chiavetta dei backup non riesce per un problema del PC, non della chiavetta: " +
		"il backup non si fa. Chiedi assistenza."
}

// rimandiDellaPagina cambia i rimandi «alla pagina Backup» in quelli giusti per chi la sta già guardando (slice 296, D-308).
var rimandiDellaPagina = strings.NewReplacer(
	"Il motivo è nella pagina Backup: ", "Il motivo è qui sotto, in «Ultimi backup»: ",
	"Il motivo è nella pagina Backup; ", "Il motivo è qui sotto, in «Prova di ripristino settimanale»; ",
	"premi «Esegui adesso» nella pagina Backup", "premi «Esegui adesso»",
	"Controlla la pagina Backup: ", "Controlla la sezione «Copia remota» qui sotto: ",
	" e la pagina Backup.", " e la sezione «Copia remota» qui sotto.",
	"il motivo è nella pagina Backup. ", "il motivo non è fra quelli conosciuti. ",
)

// TestoDellaPagina è un testo del backup (un problema, il motivo di un'esecuzione) con i rimandi della pagina Backup.
func TestoDellaPagina(t string) string { return rimandiDellaPagina.Replace(t) }

// risoltiDalBackup sono i problemi che un backup in corso può risolvere da solo.
var risoltiDalBackup = map[string]bool{ProblemaBackupFallito: true, ProblemaBackupVecchio: true}

// ProblemiDellaPagina sono i Problemi come li mostra la pagina Backup: con i suoi rimandi e, mentre un backup gira, senza
// quelli che quel backup può risolvere. Con il database rovinato restano tutti: il backup non può riuscire. Il banner e
// gli avvisi usano Allarme, che InCorso non lo guarda.
func (s Stato) ProblemiDellaPagina() []Problema {
	pp := s.Problemi()
	rovinato := slices.ContainsFunc(pp, func(p Problema) bool { return p.Codice == ProblemaDatabaseRovinato })
	var v []Problema
	for _, p := range pp {
		if !s.InCorso.IsZero() && !rovinato && risoltiDalBackup[p.Codice] {
			continue
		}
		p.Testo = TestoDellaPagina(p.Testo)
		v = append(v, p)
	}
	return v
}

// taccionoConLavoroSpento sono i problemi che con il lavoro notturno spento (-senza-lavori-automatici: sviluppo e
// banco) non sono problemi: nessun backup automatico né prova sono attesi, e senza configurazione non c'è niente da
// fare. Gli altri (chiavetta, un'esecuzione fallita anche da «Esegui adesso», prova fallita, media rovinati,
// orologio) dicono un guasto vero e suonano comunque (scelta del coordinatore, revisione della 126).
var taccionoConLavoroSpento = map[string]bool{ProblemaNonConfigurato: true, ProblemaBackupVecchio: true, ProblemaProvaMancante: true,
	ProblemaRemotoVecchio: true, ProblemaProvaRemotaMancante: true}

// Allarme sono i problemi da mostrare nel banner: tutti, tranne taccionoConLavoroSpento con il lavoro spento (la
// pagina Backup li mostra comunque).
func (s Stato) Allarme() []Problema {
	var v []Problema
	for _, p := range s.Problemi() {
		if !s.LavoroSpento || !taccionoConLavoroSpento[p.Codice] {
			v = append(v, p)
		}
	}
	return v
}
