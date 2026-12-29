#!/usr/bin/env bash
# posa-demo.sh (slice 270, D-267): posa la demo pubblica di GestRip su un server Ubuntu. NON è la posa del negozio
# (deploy/posa.sh) e si rifiuta su una macchina che ha, o ha avuto, un negozio. Si lancia con sudo:
#
#   sudo deploy/demo/posa-demo.sh [--avvia] CARTELLA    (CARTELLA contiene gestrip, negoziofinto e demo-ricambio)
#
# Crea l'utente di sistema gestrip-demo, /opt/gestrip-demo, /etc/gestrip-demo e le unità. Senza --avvia non accende e non
# abilita niente. Con --avvia vuole /etc/gestrip-demo/password, scritto a mano: la password non la sceglie la posa e non si
# stampa. Si può rilanciare, anche per cambiare i programmi o dopo una posa interrotta: se i file sono cambiati azzera la demo.
#
# Le variabili POSA_* servono SOLO alle prove in una cartella finta (tools/demo-ricambio/posa_test.go).
set -euo pipefail
umask 022

R="${POSA_RADICE:-}"
SYSTEMCTL="${POSA_SYSTEMCTL:-systemctl}"
USERADD="${POSA_USERADD:-useradd}"
GETENT="${POSA_GETENT:-getent}"
CHOWN="${POSA_CHOWN:-chown}"
STAT="${POSA_STAT:-stat}"
# Quanti secondi si aspetta un ricambio in corso: il tetto di gestrip-demo-ricambio.service.
ATTESA="${POSA_ATTESA:-1200}"

UTENTE=gestrip-demo
OPT=/opt/gestrip-demo
ETC=/etc/gestrip-demo
CONF=$ETC/apparecchio.conf
PASSWORD=$ETC/password
LUCCHETTO=$ETC/ricambio.lock
# C'è da prima di cambiare i programmi a quando la demo risponde con quelli nuovi: una posa interrotta la finisce quella dopo.
INCOMPIUTA=$ETC/posa-incompiuta
DATI=/var/lib/gestrip-demo
SYSTEMD=/etc/systemd/system
PROGRAMMI=(gestrip negoziofinto demo-ricambio)
UNITA=(gestrip-demo.service gestrip-demo-ricambio.service gestrip-demo-ricambio.timer gestrip-demo-area.mount)
# Il nome che systemd vuole per il montaggio di $DATI.
MONTAGGIO='var-lib-gestrip\x2ddemo.mount'
# Quello che dice che qui c'è, o c'è stato, un negozio.
NEGOZIO=(/var/lib/gestrip /opt/gestrip /etc/gestrip "$SYSTEMD/gestrip.service" /run/systemd/system/gestrip.service
	/usr/lib/systemd/system/gestrip.service)

QUI=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)

log() { printf 'posa-demo: %s\n' "$*"; }
rifiuta() { printf 'posa-demo: RIFIUTO: %s\n' "$*" >&2; exit 1; }

# di_root P: se P c'è, è di root e non lo scrive nessun altro. Quello che c'è qui dentro root lo esegue o ci scrive sopra.
di_root() {
	[[ -e $R$1 || -L $R$1 ]] || return 0
	[[ ! -L $R$1 ]] || rifiuta "$1 è un collegamento simbolico"
	local s
	s=$("$STAT" -c '%U:%a' -- "$R$1") || rifiuta "$1: permessi non letti"
	[[ $s =~ ^root:[0-7]+$ && $((8#${s#root:} & 8#022)) == 0 ]] ||
		rifiuta "$1 è $s: deve essere di root e scrivibile solo da root. Controlla chi l'ha cambiato prima di rilanciare"
}

# metti F SORGENTE PERMESSI: copia SORGENTE in F (di root) con una rinomina, solo se è diverso. Il temporaneo ha un nome a caso,
# creato in modo esclusivo accanto a F.
TMP=() # da togliere all'uscita
trap '((${#TMP[@]} == 0)) || rm -f -- "${TMP[@]}"' EXIT
metti() {
	local f=$1 t
	[[ ! -L $R$f ]] || rifiuta "$f è un collegamento simbolico: non lo sostituisco"
	if [[ -f $R$f ]] && cmp -s -- "$2" "$R$f"; then
		if [[ $("$STAT" -c '%U:%a' -- "$R$f") == "root:${3#0}" ]]; then
			log "$f: già fatto"
		else
			chmod "$3" -- "$R$f"
			log "$f: permessi rimessi a $3"
		fi
		return
	fi
	t=$(mktemp -- "$R$(dirname -- "$f")/.posa-demo.XXXXXXXXXX")
	TMP+=("$t")
	cat -- "$2" >"$t"
	chmod "$3" -- "$t"
	"$CHOWN" root:root -- "$t"
	mv -T -- "$t" "$R$f"
	log "$f: scritto"
}

# cartella P: di root, 0755; se c'è deve essere una cartella vera.
cartella() {
	[[ ! -L $R$1 && (! -e $R$1 || -d $R$1) ]] || rifiuta "$1 c'è ma non è una cartella vera"
	[[ -d $R$1 ]] || { mkdir -m 0755 -- "$R$1"; log "$1: creata"; }
}

AVVIA=0
if [[ ${1:-} == --avvia ]]; then
	AVVIA=1
	shift
fi
[[ $# -eq 1 && -n $1 && $1 != -* ]] || { printf 'uso: sudo %s [--avvia] CARTELLA\n' "$0" >&2; exit 2; }
SORGENTE=$1
[[ ${POSA_UID:-$(id -u)} == 0 ]] || rifiuta "la posa va lanciata da root (sudo $0 …)"
[[ -z $R || ($R == /* && $R != /) ]] || rifiuta "POSA_RADICE deve essere vuota o una cartella assoluta"

# Prima di cambiare qualunque cosa: qui non deve esserci un negozio. Nel dubbio si rifiuta.
for p in "${NEGOZIO[@]}"; do
	[[ ! -e $R$p && ! -L $R$p ]] || rifiuta "c'è $p: questa è la macchina di un negozio, e la demo qui non si mette mai"
done
stato=$("$SYSTEMCTL" show -p LoadState --value gestrip.service) || rifiuta "systemctl non risponde: non so se qui c'è un negozio"
[[ $stato == not-found ]] || rifiuta "systemd conosce gestrip.service ($stato): questa è la macchina di un negozio"
if "$GETENT" passwd gestrip >/dev/null; then
	rifiuta "c'è l'utente gestrip: questa è, o è stata, la macchina di un negozio"
fi
for p in "${PROGRAMMI[@]}"; do
	[[ -f $SORGENTE/$p && ! -L $SORGENTE/$p ]] || rifiuta "manca il programma $p in $SORGENTE"
done
for u in "${UNITA[@]}"; do
	[[ -f $QUI/$u && ! -L $QUI/$u ]] || rifiuta "manca $u accanto a posa-demo.sh: copia la cartella deploy/demo/ intera"
done

# Destinazione, sorgente e permessi di ogni file, uno dopo l'altro.
FILE=()
for p in "${PROGRAMMI[@]}"; do FILE+=("$OPT/bin/$p" "$SORGENTE/$p" 0755); done
for u in "${UNITA[@]}"; do
	nome=$u
	[[ $u != *.mount ]] || nome=$MONTAGGIO
	FILE+=("$SYSTEMD/$nome" "$QUI/$u" 0644)
done
for p in "$OPT" "$OPT/bin" "$ETC" "$CONF" "$LUCCHETTO" "$INCOMPIUTA"; do di_root "$p"; done
for ((i = 0; i < ${#FILE[@]}; i += 3)); do di_root "${FILE[i]}"; done

if riga=$("$GETENT" passwd "$UTENTE"); then
	IFS=: read -r _ _ uid _ _ _ shell <<<"$riga"
	[[ $uid =~ ^[0-9]+$ && $uid -ge 1 && $uid -le 999 && $shell == */nologin ]] ||
		rifiuta "l'utente $UTENTE c'è ma non è di sistema e senza login (uid $uid, shell $shell)"
	log "utente $UTENTE: già fatto"
else
	"$USERADD" --system --user-group --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin \
		--comment "GestRip demo" "$UTENTE"
	log "utente $UTENTE: creato (di sistema, senza login)"
fi
for c in "$OPT" "$OPT/bin" "$ETC" "$DATI"; do cartella "$c"; done

if [[ -e $R$CONF || -L $R$CONF ]]; then
	log "$CONF: c'è già, non lo tocco"
else
	bozza=$(mktemp)
	TMP+=("$bozza")
	cat >"$bozza" <<'FINE'
# Configurazione della demo pubblica di GestRip (scritta da posa-demo.sh). Righe «chiave = valore».
demo = si
# Ogni quanto la demo si azzera, ore intere da 1h a 24h. È l'unico posto: da qui lo leggono il ricambio e i testi della
# demo. Dopo averlo cambiato: sudo /opt/gestrip-demo/bin/demo-ricambio subito
demo_ricambio = 2h
# Gli indirizzi su cui si costruiscono i link, quando ci sono:
# indirizzo_interno = https://demo.example
# indirizzo_pubblico = https://cliente.demo.example
FINE
	metti "$CONF" "$bozza" 0644
fi
# Il lucchetto del ricambio: lo apre solo root.
(umask 077 && : >>"$R$LUCCHETTO")

pronta=1
if [[ ! -e $R$PASSWORD && ! -L $R$PASSWORD ]]; then
	pronta=0
else
	s=$("$STAT" -c '%U:%a' -- "$R$PASSWORD")
	[[ -f $R$PASSWORD && ! -L $R$PASSWORD && ($s == "$UTENTE:400" || $s == "$UTENTE:600") ]] ||
		rifiuta "$PASSWORD è $s: deve essere un file di $UTENTE, leggibile solo da lui (0400)"
fi

# Una posa per volta fino alla fine: il lucchetto del ricambio qui sotto si lascia prima.
exec 8<"$R$ETC"
flock -n 8 || rifiuta "un'altra posa della demo è in corso"

# Da qui a prima di «subito» nessun ricambio: accendere la demo mentre uno l'ha fermata la farebbe partire sulle cartelle che sta
# scambiando.
exec 9<"$R$LUCCHETTO"
flock -n 9 || { log "c'è un ricambio in corso: aspetto che finisca"; flock -w "$ATTESA" 9; } ||
	rifiuta "il ricambio in corso non finisce: guarda journalctl -u gestrip-demo-ricambio"

for ((i = 0; i < ${#FILE[@]}; i += 3)); do
	if ! cmp -s -- "${FILE[i + 1]}" "$R${FILE[i]}"; then
		: >"$R$INCOMPIUTA"
		sync -- "$R$INCOMPIUTA" "$R$ETC"
		break
	fi
done
for ((i = 0; i < ${#FILE[@]}; i += 3)); do metti "${FILE[@]:i:3}"; done
"$SYSTEMCTL" daemon-reload

if ((pronta == 0)); then
	log "manca la password dei visitatori (almeno 12 caratteri). Scrivila senza lasciarla nella cronologia:"
	log "  sudo install -o $UTENTE -g $UTENTE -m 0400 /dev/stdin $PASSWORD    (la riga, Invio, poi Ctrl+D)"
	((AVVIA == 0)) || rifiuta "senza $PASSWORD la demo non si accende"
fi
if ((AVVIA == 0)); then
	log "posata. Niente è stato acceso: per accendere, sudo $0 --avvia $SORGENTE"
	exit 0
fi
# Fuori dall'unità il pacchetto di prova deve partire: se è già fermo qui, la stessa prova dentro l'unità riesce comunque.
if "$R$OPT/bin/demo-ricambio" rete 2>/dev/null; then
	log "ATTENZIONE: un firewall di questa macchina blocca già 192.0.2.1, quindi la prova dell'unità non distingue: controlla a mano"
	log "  che systemd applichi IPAddressDeny (journalctl -b | grep -i 'bpf')"
fi
"$SYSTEMCTL" enable --now gestrip-demo.service gestrip-demo-ricambio.timer
flock -u 9
exec 9<&-
if [[ -e $R$INCOMPIUTA ]]; then
	log "i file sono cambiati, ora o in una posa interrotta: azzero la demo, così riparte con quelli nuovi"
	"$R$OPT/bin/demo-ricambio" subito # riesce solo se la demo risponde
	rm -f -- "$R$INCOMPIUTA"
fi
log "gestrip-demo.service: $("$SYSTEMCTL" is-active gestrip-demo.service || true)"
