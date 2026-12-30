#!/usr/bin/env bash
# posa.sh (slice 225a, D-236): posa GestRip su un Ubuntu già installato. Si lancia con sudo, dalla cartella deploy/
# (le unità systemd le prende accanto a sé):
#
#   sudo deploy/posa.sh [--avvia] CARTELLA   (una versione già estratta, nella forma di
#                                             /opt/gestrip/releases/<versione>: bin/gestrip e i file accanto)
#   sudo deploy/posa.sh [--avvia] BINARIO    (il solo programma: diventa releases/<versione>/bin/gestrip)
#
# Crea l'utente di sistema gestrip, le cartelle, /etc/gestrip/apparecchio.conf (solo alla prima posa), copia la versione in
# /opt/gestrip/releases/<versione> e fa puntare current a lei (solo se current manca), installa e abilita le unità e
# spegne la sospensione. gestrip.service si abilita ma NON si avvia (prima vanno messi i dati: import o ripristino),
# salvo con --avvia; la path dello scambio e il timer della notte si avviano subito. Si può rilanciare: quello che è
# già a posto non si tocca (riga «già fatto»). Quello che c'è ma non è come deve essere (proprietario, permessi, un
# utente gestrip non di sistema, una versione diversa con lo stesso numero, un current su un'altra versione) NON si
# corregge: la posa si ferma con un messaggio che dice cosa e dove, e codice d'uscita 1. Non è un aggiornamento: per
# cambiare versione c'è gestrip aggiorna.
#
# Le variabili POSA_* servono SOLO alle prove in una cartella finta (cmd/gestrip/posa_linux_test.go); in negozio non si
# usano: POSA_RADICE mette un prefisso a tutti i percorsi assoluti, POSA_UID prende il posto di `id -u`, POSA_SYSTEMCTL,
# POSA_USERADD, POSA_GETENT, POSA_RUNUSER, POSA_CHOWN e POSA_STAT dei comandi omonimi, POSA_SALUTE dell'indirizzo di
# /healthz e POSA_ATTESA dei secondi da aspettare.
set -euo pipefail
umask 022

R="${POSA_RADICE:-}"
SYSTEMCTL="${POSA_SYSTEMCTL:-systemctl}"
USERADD="${POSA_USERADD:-useradd}"
GETENT="${POSA_GETENT:-getent}"
RUNUSER="${POSA_RUNUSER:-runuser}"
CHOWN="${POSA_CHOWN:-chown}"
STAT="${POSA_STAT:-stat}"

# Gli stessi nomi delle costanti del codice (un test lo controlla): internal/scambio (Radice, CartellaDati,
# CartellaRichiesta, CartellaStato, NomeServizio, IndirizzoSalute), internal/aggiorna (releases, current), internal/apparecchio
# (PercorsoConfigurazione), internal/backup (secrets), internal/pacchetto (manifest.json e la sua firma).
UTENTE=gestrip
OPT=/opt/gestrip
RELEASES=$OPT/releases
CURRENT=$OPT/current
ETC=/etc/gestrip
CONF=$ETC/apparecchio.conf
DATI=/var/lib/gestrip
SCAMBIO=$DATI/scambio
SEGRETI=$DATI/secrets
STATO=/var/lib/gestrip-scambio
SYSTEMD=/etc/systemd/system
LOGIND_DIR=/etc/systemd/logind.conf.d
LOGIND=$LOGIND_DIR/gestrip.conf
UNITA=(gestrip.service gestrip-scambio.path gestrip-scambio.service gestrip-notte.service gestrip-notte.timer)
ACCESE=(gestrip.service gestrip-scambio.path gestrip-notte.timer)
SONNO=(sleep.target suspend.target hibernate.target hybrid-sleep.target)
MANIFEST=manifest.json
FIRMA=manifest.json.minisig
SALUTE=127.0.0.1:27101
ATTESA=60
VERSIONE_RE='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-beta\.[1-9][0-9]*)?$'

QUI=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
FATTI=()
TMP=""
SCRITTO=0
trap '[[ -z $TMP ]] || rm -rf -- "$TMP"' EXIT

log() { printf 'posa: %s\n' "$*"; }
fatto() { FATTI+=("$*"); log "$*"; }
rifiuta() { printf 'posa: RIFIUTO: %s\nposa: non ho corretto niente; quello già fatto prima di questa riga resta.\n' "$*" >&2; exit 1; }

# stato_di P: «proprietario:gruppo:permessi» (per esempio gestrip:gestrip:750), senza seguire un collegamento.
stato_di() { "$STAT" -c '%U:%G:%a' -- "$R$1"; }

# chiedi_salute INDIRIZZO: «ok» o «unavailable» come li dice /healthz (200 e 503), «altro» per ogni altra risposta, vuoto se non
# risponde nessuno. Con /dev/tcp di bash e non con curl, che su un Ubuntu appena installato può mancare. Un server che non chiude la
# connessione si lascia dopo 5 secondi, tenendo quello che ha detto.
chiedi_salute() {
	local r
	# shellcheck disable=SC2016 # $1 e $2 li espande il bash di dentro
	r=$(timeout 5 bash -c 'exec 3<>"/dev/tcp/$1/$2" && printf "GET /healthz HTTP/1.0\r\nHost: %s:%s\r\n\r\n" "$1" "$2" >&3 &&
		exec cat <&3' _ "${1%:*}" "${1##*:}" 2>/dev/null | head -c 4096 | tr -d '\r' | tr '\0' '?') || true
	case $r in
	"") ;;
	"HTTP/1."[01]" 200 "*$'\n\nok') [[ ${r#*$'\n\n'} == ok ]] && echo ok || echo altro ;;
	"HTTP/1."[01]" 503 "*$'\n\nunavailable') [[ ${r#*$'\n\n'} == unavailable ]] && echo unavailable || echo altro ;;
	*) echo altro ;;
	esac
}

# aspetta_salute: chiede ogni secondo fino a «ok», per al più ATTESA secondi, e dà l'ultima risposta. «unavailable» non basta per
# smettere: la dice anche un serve che sta ancora partendo.
aspetta_salute() {
	local r ultima="" fine=$((SECONDS + ${POSA_ATTESA:-$ATTESA}))
	while :; do
		r=$(chiedi_salute "${POSA_SALUTE:-$SALUTE}")
		ultima=${r:-$ultima}
		if [[ $r == ok ]] || ((SECONDS >= fine)); then break; fi
		sleep 1
	done
	printf '%s' "$ultima"
}

# cartella P PROPRIETARIO:GRUPPO PERMESSI: la crea se manca; se c'è deve essere già così. Si crea come P.posa-tmp, con
# proprietario e permessi, e poi prende il nome con una rinomina: una posa interrotta non lascia mai P di root al posto
# di P dell'utente (resta al più P.posa-tmp vuota, che la posa dopo toglie).
cartella() {
	local p=$1 chi=$2 modo=$3 s
	if [[ -d $R$p.posa-tmp && ! -L $R$p.posa-tmp ]]; then
		rmdir -- "$R$p.posa-tmp" || rifiuta "$p.posa-tmp, resto di una posa interrotta, non è vuota: va guardata a mano"
		fatto "$p.posa-tmp: tolta (resto di una posa interrotta)"
	fi
	if [[ -L $R$p ]]; then
		rifiuta "$p è un collegamento simbolico: deve essere una cartella vera"
	elif [[ -e $R$p ]]; then
		[[ -d $R$p ]] || rifiuta "$p c'è ma non è una cartella"
		s=$(stato_di "$p")
		[[ $s == "$chi:$modo" ]] || rifiuta "$p è $s (proprietario:gruppo:permessi), atteso $chi:$modo: va sistemata a mano"
		log "$p: già fatto ($chi $modo)"
	else
		mkdir -m "$modo" -- "$R$p.posa-tmp"
		"$CHOWN" "$chi" -- "$R$p.posa-tmp"
		mv -T -- "$R$p.posa-tmp" "$R$p"
		fatto "$p: creata ($chi $modo)"
	fi
}

# metti_testo F TESTO e metti_file F SORGENTE: scrivono F (root, 0644) con una rinomina, solo se il contenuto è
# diverso; SCRITTO dice se hanno scritto. Mai sopra un collegamento simbolico (un'unità mascherata resta mascherata).
metti_testo() { prepara "$1" && printf '%s' "$2" >"$R$1.posa-tmp" && sostituisci "$1"; }
metti_file() { prepara "$1" && cp -- "$2" "$R$1.posa-tmp" && sostituisci "$1"; }
prepara() {
	if [[ -L $R$1 ]]; then
		rifiuta "$1 è un collegamento simbolico (forse un'unità mascherata): non lo sostituisco"
	fi
}
sostituisci() {
	local f=$1
	if [[ -f $R$f ]] && cmp -s -- "$R$f.posa-tmp" "$R$f"; then
		rm -f -- "$R$f.posa-tmp"
		log "$f: già fatto"
		SCRITTO=0
	else
		chmod 0644 -- "$R$f.posa-tmp"
		"$CHOWN" root:root -- "$R$f.posa-tmp"
		mv -T -- "$R$f.posa-tmp" "$R$f"
		fatto "$f: scritto"
		SCRITTO=1
	fi
}

# Manifest e firma nella radice di una versione (slice 261, D-256) li lascia l'aiutante e non sono del programma: non
# contano nei confronti. Solo lì e solo se sono file normali: gli stessi nomi più in basso si confrontano come tutti.
# voci_radice D: tipo e nome di ogni altra voce della radice di D, una per riga (un a capo in un nome diventa «/»).
voci_radice() {
	find "$1" -mindepth 1 -maxdepth 1 ! \( -type f \( -name "$MANIFEST" -o -name "$FIRMA" \) \) -printf '%y %f\0' |
		LC_ALL=C sort -z | tr '\n\0' '/\n'
}
# stessa_versione A B: stesso contenuto. Le stesse voci nella radice, poi diff voce per voce: conta solo la sua uscita,
# mai il testo, e un suo errore vale «diverse».
stessa_versione() {
	# In C: con un altro locale read si mangia l'a capo dopo un byte che sembra l'inizio di una lettera accentata.
	local voci altre riga nome LC_ALL=C
	voci=$(voci_radice "$1") && altre=$(voci_radice "$2") || return 1
	[[ $voci == "$altre" ]] || return 1
	while IFS= read -r riga; do
		nome=${riga#* }
		nome=${nome//\//$'\n'}
		diff -rq --no-dereference -- "$1/$nome" "$2/$nome" >/dev/null || return 1
	done <<<"$voci"
}

AVVIA=0
if [[ ${1:-} == --avvia ]]; then
	AVVIA=1
	shift
fi
[[ $# -eq 1 && -n $1 && $1 != -* ]] || { printf 'uso: sudo %s [--avvia] CARTELLA|BINARIO\n' "$0" >&2; exit 2; }
SORGENTE=$1
[[ ${POSA_UID:-$(id -u)} == 0 ]] || rifiuta "la posa va lanciata da root (sudo $0 …)"
[[ -z $R || ($R == /* && $R != /) ]] || rifiuta "POSA_RADICE deve essere vuota o una cartella assoluta"
for p in /opt /var/lib "$SYSTEMD"; do
	[[ -d $R$p ]] || rifiuta "manca $p: non è un Ubuntu con systemd"
done
if [[ -d $SORGENTE && ! -L $SORGENTE ]]; then
	[[ -f $SORGENTE/bin/gestrip && ! -L $SORGENTE/bin/gestrip ]] || rifiuta "$SORGENTE non ha bin/gestrip (un file vero)"
	[[ -z $(find "$SORGENTE" ! -type f ! -type d -print -quit) ]] ||
		rifiuta "$SORGENTE contiene collegamenti simbolici o file speciali: la versione si copia solo con file e cartelle"
elif [[ ! -f $SORGENTE || -L $SORGENTE ]]; then
	rifiuta "$SORGENTE non è una cartella né un file"
fi
# Le unità stanno accanto a posa.sh (la cartella deploy/ intera): si guardano prima di cambiare qualunque cosa.
for u in "${UNITA[@]}"; do
	[[ -f $QUI/$u && ! -L $QUI/$u ]] || rifiuta "manca $u accanto a posa.sh ($QUI): copia la cartella deploy/ intera"
done

# 1. Utente del servizio: di sistema, senza login, gruppo principale suo; senza home (/nonexistent).
if riga=$("$GETENT" passwd "$UTENTE"); then
	IFS=: read -r _ _ uid gid _ _ shell <<<"$riga"
	# shellcheck disable=SC2015 # rifiuta esce: vale per tutte e due le condizioni, come si vuole
	[[ $uid =~ ^[0-9]+$ ]] && ((uid >= 1 && uid <= 999)) ||
		rifiuta "l'utente $UTENTE c'è ma non è un utente di sistema (uid $uid, atteso fra 1 e 999)"
	gruppo=$("$GETENT" group "$UTENTE") || rifiuta "l'utente $UTENTE c'è ma il gruppo $UTENTE no"
	IFS=: read -r _ _ ggid _ <<<"$gruppo"
	[[ $gid == "$ggid" && $gid != 0 ]] || rifiuta "il gruppo principale dell'utente $UTENTE (gid $gid) non è il gruppo $UTENTE"
	case $shell in
	*/nologin | */false) ;;
	*) rifiuta "l'utente $UTENTE ha una shell di login ($shell)" ;;
	esac
	log "utente $UTENTE: già fatto (di sistema, uid $uid, senza login)"
else
	if "$GETENT" group "$UTENTE" >/dev/null; then
		rifiuta "il gruppo $UTENTE c'è ma l'utente $UTENTE no: non so chi l'ha creato"
	fi
	"$USERADD" --system --user-group --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin \
		--comment GestRip "$UTENTE"
	fatto "utente $UTENTE: creato (di sistema, senza login, senza home)"
fi

# 2. Cartelle, come le vuole il codice (deploy/README.md).
cartella "$OPT" root:root 755
cartella "$RELEASES" root:root 755
cartella "$ETC" root:root 755
cartella "$DATI" "$UTENTE:$UTENTE" 750
cartella "$SCAMBIO" "$UTENTE:$UTENTE" 700
cartella "$STATO" root:root 755
if [[ -e $R$SEGRETI || -L $R$SEGRETI ]]; then
	[[ -d $R$SEGRETI && ! -L $R$SEGRETI ]] || rifiuta "$SEGRETI c'è ma non è una cartella vera"
	s=$(stato_di "$SEGRETI")
	[[ ${s%:*} == "$UTENTE:$UTENTE" && $(((8#${s##*:}) & 8#077)) == 0 ]] ||
		rifiuta "$SEGRETI è $s: deve essere di $UTENTE:$UTENTE e senza permessi per gruppo e altri"
	log "$SEGRETI: c'è, non la tocco"
fi

# 3. Configurazione della macchina: solo se manca e current non c'è ancora. Nessun indirizzo e nessuna chiavetta: li scrivono le slice dopo.
if [[ -L $R$CONF ]]; then
	rifiuta "$CONF è un collegamento simbolico: GestRip non lo leggerebbe"
elif [[ -e $R$CONF ]]; then
	s=$(stato_di "$CONF")
	[[ -f $R$CONF && ${s%%:*} == root && $(((8#${s##*:}) & 8#022)) == 0 ]] ||
		rifiuta "$CONF è $s: deve essere un file di root non scrivibile da gruppo e altri"
	# serve lo legge come utente del servizio: un file che lui non può leggere (per esempio root 0600) ferma l'avvio.
	"$RUNUSER" -u "$UTENTE" -- test -r "$R$CONF" ||
		rifiuta "$CONF ($s) non è leggibile dall'utente $UTENTE: GestRip non partirebbe (va bene root 0644)"
	log "$CONF: c'è già, non lo tocco"
elif [[ -e $R$CURRENT || -L $R$CURRENT ]]; then
	# La posa scrive il file prima di current: se manca, qualcuno l'ha tolto. Uno nuovo, quasi vuoto, nasconderebbe il guasto (D-298).
	rifiuta "$CONF manca, ma GestRip è già installato ($CURRENT c'è): non ne scrivo uno nuovo. Rimetti la copia che hai messo da \
parte; se non c'è, vedi deploy/README.md, «Se manca il file di configurazione»"
else
	metti_testo "$CONF" "# Configurazione di questo PC per GestRip (scritta da posa.sh). Righe «chiave = valore».
# Le righe degli indirizzi (indirizzo_interno, indirizzo_pubblico), della chiavetta dei backup (backup_chiavetta) e
# dell'AI del negozio (sidecar_estrazione_*) le aggiunge l'installazione quando le cose ci sono.
aggiornamenti_canale = stabile
"
fi

# Resti di una posa interrotta (le temporanee hanno nomi solo della posa: aggiorna non li conosce e non li tocca).
for t in "$R$RELEASES"/.posa.tmp-* "$R$OPT/.current.tmp-posa" "$R$CONF.posa-tmp" "$R$SYSTEMD"/*.posa-tmp \
	"$R$LOGIND.posa-tmp"; do
	if [[ -e $t || -L $t ]]; then
		rm -rf -- "$t"
		fatto "${t#"$R"}: tolta (resto di una posa interrotta)"
	fi
done

# 4. current prima di tutto: se c'è già, la posa non copia niente. Deve puntare a releases/<versione> con lo stesso
# contenuto di SORGENTE (la stessa posa di prima: già fatto); un'altra versione o un altro contenuto si rifiutano (la
# posa non è un aggiornamento).
if [[ -L $R$CURRENT ]]; then
	punta=$(readlink -- "$R$CURRENT")
	V=${punta#releases/}
	[[ $punta == "releases/$V" && $V =~ $VERSIONE_RE && -d $R$RELEASES/$V && ! -L $R$RELEASES/$V ]] ||
		rifiuta "$CURRENT punta a «$punta», che non è una versione installata: va controllato a mano"
	if [[ -d $SORGENTE ]]; then
		uguale() { stessa_versione "$SORGENTE" "$R$RELEASES/$V"; }
	else
		uguale() { cmp -s -- "$SORGENTE" "$R$RELEASES/$V/bin/gestrip"; }
	fi
	uguale || rifiuta "$CURRENT punta già a releases/$V, diversa da $SORGENTE: la posa non è un aggiornamento, per \
cambiare versione usa gestrip aggiorna (come utente $UTENTE)"
	log "$RELEASES/$V e $CURRENT: già fatto (current punta a releases/$V, uguale a $SORGENTE)"
elif [[ -e $R$CURRENT ]]; then
	rifiuta "$CURRENT c'è ma non è un collegamento simbolico: va spostato a mano"
else
	# La versione: copiata in una cartella temporanea dentro releases (root, 0755 e 0644 come l'aiutante), il suo
	# numero lo dice il programma stesso, lanciato come utente del servizio; poi sync e una rinomina in
	# releases/<versione>.
	TMP=$(mktemp -d "$R$RELEASES/.posa.tmp-XXXXXX")
	if [[ -d $SORGENTE ]]; then
		cp -R -- "$SORGENTE/." "$TMP/"
	else
		mkdir -- "$TMP/bin"
		cp -- "$SORGENTE" "$TMP/bin/gestrip"
	fi
	find "$TMP" -type d -exec chmod 0755 {} +
	find "$TMP" -type f -perm /111 -exec chmod 0755 {} +
	find "$TMP" -type f ! -perm /111 -exec chmod 0644 {} +
	chmod 0755 -- "$TMP/bin/gestrip"
	"$CHOWN" -R root:root -- "$TMP"
	uscita=$(cd / && "$RUNUSER" -u "$UTENTE" -- "$TMP/bin/gestrip" versione) ||
		rifiuta "$SORGENTE: il programma non risponde a «versione»"
	V=${uscita%%$'\n'*}
	[[ $V =~ $VERSIONE_RE ]] || rifiuta "il programma dice «$V», che non è una versione (una build di sviluppo non si posa)"
	nome=$(basename -- "$SORGENTE")
	if [[ -d $SORGENTE && $nome =~ $VERSIONE_RE && $nome != "$V" ]]; then
		rifiuta "la cartella si chiama $nome ma il programma dice $V"
	fi
	DEST=$RELEASES/$V
	# Tipo, permessi e percorso, uno per riga (un a capo in un nome diventa \001).
	elenco() {
		(cd "$1" && find . ! \( -type f \( -path "./$MANIFEST" -o -path "./$FIRMA" \) \) -printf '%y %m %p\0' |
			LC_ALL=C sort -z | tr '\n\0' '\001\n')
	}
	if [[ -e $R$DEST || -L $R$DEST ]]; then
		if [[ -d $R$DEST && ! -L $R$DEST ]] && stessa_versione "$TMP" "$R$DEST" &&
			voluti=$(elenco "$TMP") && presenti=$(elenco "$R$DEST") && [[ $voluti == "$presenti" ]]; then
			log "$DEST: già fatto (identica)"
			rm -rf -- "$TMP"
			TMP=""
		else
			rifiuta "$DEST c'è già ed è diversa da $SORGENTE: due versioni con lo stesso numero, va controllato a mano"
		fi
	else
		sync -f -- "$TMP"
		mv -T -- "$TMP" "$R$DEST"
		TMP=""
		sync -f -- "$R$RELEASES"
		fatto "$DEST: copiata"
	fi
	# current: un collegamento simbolico relativo releases/<versione> sul nome temporaneo, poi la rinomina solo se
	# current manca ancora (mv non sa fare RENAME_NOREPLACE: resta una finestra fra il controllo e la rinomina, vedi
	# deploy/README.md), con sync prima e dopo.
	ln -s -- "releases/$V" "$R$OPT/.current.tmp-posa"
	sync -f -- "$R$OPT"
	if [[ -e $R$CURRENT || -L $R$CURRENT ]]; then
		rm -f -- "$R$OPT/.current.tmp-posa"
		rifiuta "$CURRENT è comparso durante la posa: non lo sostituisco, va controllato a mano"
	fi
	mv -T -- "$R$OPT/.current.tmp-posa" "$R$CURRENT"
	sync -f -- "$R$OPT"
	fatto "$CURRENT: punta a releases/$V"
fi

# 5. Unità: copiate solo se diverse, poi abilitate. La path dello scambio e il timer della notte si avviano subito;
# gestrip.service si avvia solo con --avvia (senza dati, serve partirebbe con un database vuoto). Un'unità già uguale si
# ricarica se lo chiede systemd (NeedDaemonReload=yes): una posa interrotta può averla scritta senza arrivare al
# daemon-reload. Nessuna risposta, o un errore, vale «no».
ricarica=0
attivo_prima=$("$SYSTEMCTL" is-active gestrip.service 2>/dev/null || true)
for u in "${UNITA[@]}"; do
	metti_file "$SYSTEMD/$u" "$QUI/$u"
	cambiata=$SCRITTO
	if ((SCRITTO == 0)) && risposta=$("$SYSTEMCTL" show -p NeedDaemonReload --value "$u" 2>/dev/null) && [[ $risposta == yes ]]; then
		log "$u: già uguale su disco, ma systemd chiede di ricaricarla: serve daemon-reload"
		cambiata=1
	fi
	((cambiata == 0)) || ricarica=1
	if ((cambiata)) && [[ $u == gestrip.service && $attivo_prima == active ]]; then
		motivo="è stata riscritta mentre era attiva: vale"
		((SCRITTO)) || motivo="è attiva e va ricaricata: se era cambiata, vale"
		log "ATTENZIONE: gestrip.service $motivo dal prossimo riavvio del servizio" \
			"(sudo systemctl restart gestrip, fuori dall'orario del negozio)"
	fi
done
if ((ricarica)); then
	"$SYSTEMCTL" daemon-reload
	fatto "systemctl daemon-reload"
fi
for u in "${ACCESE[@]}"; do
	abilitata=$("$SYSTEMCTL" is-enabled "$u" 2>/dev/null || true)
	attiva=$("$SYSTEMCTL" is-active "$u" 2>/dev/null || true)
	if [[ $u == gestrip.service && $AVVIA == 0 ]]; then
		if [[ $abilitata == enabled ]]; then
			log "$u: già fatto (abilitata)"
		else
			"$SYSTEMCTL" enable "$u"
			fatto "$u: abilitata (non avviata: senza --avvia)"
		fi
	elif [[ $abilitata == enabled && $attiva == active ]]; then
		log "$u: già fatto (abilitata e attiva)"
	else
		"$SYSTEMCTL" enable --now "$u"
		fatto "$u: abilitata e avviata"
	fi
done

# 6. Sospensione spenta (domanda B): i target del sonno mascherati e logind che ignora i tasti e il coperchio. Il
# drop-in di logind vale dal prossimo avvio (riavviare logind chiuderebbe le sessioni); i target mascherati bastano già.
for t in "${SONNO[@]}"; do
	if [[ $("$SYSTEMCTL" is-enabled "$t" 2>/dev/null || true) == masked ]]; then
		log "$t: già fatto (mascherato)"
	else
		"$SYSTEMCTL" mask "$t"
		fatto "$t: mascherato"
	fi
done
cartella "$LOGIND_DIR" root:root 755
metti_testo "$LOGIND" "# Scritto da posa.sh (GestRip): il PC del negozio non va mai in sospensione.
[Login]
HandleSuspendKey=ignore
HandleHibernateKey=ignore
HandleLidSwitch=ignore
HandleLidSwitchExternalPower=ignore
HandleLidSwitchDocked=ignore
IdleAction=ignore
"

# 7. Controllo finale: il programma di current, lanciato come utente del servizio (runuser: è fatto per root, non
# chiede password e non dipende da sudoers; i comandi del tecnico invece si danno con sudo -u gestrip). Poi lo stato
# vero di gestrip.service.
uscita=$(cd / && "$RUNUSER" -u "$UTENTE" -- "$R$CURRENT/bin/gestrip" versione) ||
	rifiuta "$CURRENT/bin/gestrip non risponde a «versione» come utente $UTENTE"
log "gestrip versione (utente $UTENTE): ${uscita%%$'\n'*}"
if ((${#FATTI[@]} == 0)); then
	log "riassunto: niente da fare, era già tutto a posto"
else
	log "riassunto: ${#FATTI[@]} cose fatte:"
	printf 'posa:   - %s\n' "${FATTI[@]}"
fi
# «active» non basta: con il giornale fermo serve resta acceso solo per la pagina «GestRip è fermo» (slice 277 e 287).
stato=$("$SYSTEMCTL" is-active gestrip.service 2>/dev/null || true)
salute=""
if [[ $stato == active ]]; then
	log "aspetto che GestRip risponda (al più $ATTESA secondi)"
	salute=$(aspetta_salute)
	stato=$("$SYSTEMCTL" is-active gestrip.service 2>/dev/null || true)
elif [[ $AVVIA == 0 && $stato == inactive ]]; then # «activating» e «failed» no: è già partito
	stato="non avviato"
fi
if [[ $stato == "non avviato" ]]; then
	log "stato: gestrip.service abilitato, non avviato"
	log "prossimo passo: metti i dati (import: docs/guida-import.md; ripristino da un backup: capitolo 11 del manuale," \
		"«Backup e ripristino»), poi avvia con: sudo systemctl start gestrip"
elif [[ $stato != active ]]; then
	log "stato: gestrip.service ${stato:-sconosciuto}: controlla con journalctl -u gestrip"
elif [[ $salute == ok ]]; then
	log "stato: GestRip lavora (gestrip.service attivo e risponde)"
elif [[ $salute == unavailable ]]; then
	log "ATTENZIONE: gestrip.service è attivo ma GestRip NON lavora: è fermo o non riesce a leggere i dati. Il motivo:" \
		"journalctl -u gestrip"
elif [[ -z $salute ]]; then
	log "ATTENZIONE: gestrip.service è attivo ma GestRip non risponde ancora: può essere che stia preparando i dati. Riprova" \
		"fra qualche minuto con: curl http://$SALUTE/healthz (deve dire «ok»); se non cambia, journalctl -u gestrip"
else
	log "ATTENZIONE: su $SALUTE risponde qualcosa che non è GestRip: controlla con journalctl -u gestrip"
fi
log "i comandi della console si danno come utente del servizio: sudo -u $UTENTE $CURRENT/bin/gestrip …"
