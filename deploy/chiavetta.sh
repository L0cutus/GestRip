#!/usr/bin/env bash
# chiavetta.sh (slice 230, D-303): il montaggio fisso della chiavetta dei backup in /media/gestrip-backup. Si lancia con sudo,
# dopo posa.sh:
#
#   sudo deploy/chiavetta.sh          elenca i file system che vede, e non cambia niente
#   sudo deploy/chiavetta.sh UUID     prepara il montaggio di quella chiavetta (l'UUID è nell'elenco)
#
# NON formatta e NON cancella niente: la chiavetta arriva già formattata. La riconosce dall'UUID del file system, mai
# dall'etichetta: una chiavetta qualunque con lo stesso nome non diventa quella dei backup. Scrive l'unità di montaggio, agganciata
# al dispositivo (si monta all'accensione e ogni volta che la si inserisce; se manca, l'accensione non aspetta), prova a scriverci
# come utente gestrip e solo alla fine aggiunge backup_chiavetta ad apparecchio.conf, se quella riga non c'è.
#
# Prima tutti i controlli, poi le scritture: un RIFIUTO vuol dire che non è cambiato niente. Se fallisce dopo, dice che cosa ha
# lasciato e come si toglie. Si può rilanciare, anche con l'UUID di una chiavetta nuova. Motivi in deploy/README.md.
#
# Le variabili CHIAVETTA_* servono SOLO alle prove in una cartella finta (cmd/gestrip/chiavetta_linux_test.go): CHIAVETTA_RADICE
# mette un prefisso ai percorsi, CHIAVETTA_UID prende il posto di `id -u`, CHIAVETTA_COMANDI è una cartella messa davanti nel PATH.
set -euo pipefail
umask 022
export LC_ALL=C.UTF-8
[[ -z ${CHIAVETTA_COMANDI:-} ]] || PATH=$CHIAVETTA_COMANDI:$PATH

R="${CHIAVETTA_RADICE:-}"
UTENTE=gestrip
# Lo stesso percorso di ReadWritePaths in gestrip.service e gestrip-notte.service, e di chiavettaDellUnità nel codice (un test lo controlla).
PUNTO=/media/gestrip-backup
UNITA='media-gestrip\x2dbackup.mount'
SYSTEMD=/etc/systemd/system
CONF=/etc/gestrip/apparecchio.conf
DATI=/var/lib/gestrip
CHIAVE=backup_chiavetta
NUOVO=$CONF.chiavetta-tmp

# I file preparati accanto, se ci si ferma a metà.
trap 'rm -f -- "$R$NUOVO" "$R$SYSTEMD/$UNITA.chiavetta-tmp"' EXIT

log() { printf 'chiavetta: %s\n' "$*"; }
rifiuta() { printf 'chiavetta: RIFIUTO: %s\nchiavetta: non ho cambiato niente.\n' "$*" >&2; exit 1; }
# fallito: dopo la prima scrittura. Dice che cosa è rimasto e come si toglie.
fallito() {
	printf 'chiavetta: NON RIUSCITO: %s\n' "$*" >&2
	cat >&2 <<-FINE
		chiavetta: sulla chiavetta non ho cancellato niente. Su questo PC è rimasto il montaggio, che riprova a ogni inserimento.
		chiavetta: puoi sistemare il problema e rilanciare lo stesso comando, oppure togliere tutto con:
		  sudo systemctl disable --now '$UNITA'
		  sudo rm '$SYSTEMD/$UNITA'
		  sudo systemctl daemon-reload
		chiavetta: la cartella vuota $PUNTO può restare. $CONF non è cambiato.
	FINE
	exit 1
}

elenca() {
	log "file system che vedo su questo PC (non cambio niente):"
	lsblk -o NAME,SIZE,TYPE,FSTYPE,LABEL,UUID,MOUNTPOINT,MODEL
	log "trova la chiavetta dei backup dalla grandezza e dal modello, poi: sudo $0 UUID"
}

# dischi_di DISPOSITIVO: i dischi interi su cui sta, uno per riga (vuoto se non si sa).
dischi_di() { lsblk -nrspo NAME,TYPE -- "$1" 2>/dev/null | awk '$2 == "disk" {print $1}' | sort -u; }
# dischi_del_percorso P: i dischi del file system che contiene P. findmnt scrive «/dev/x[/sottovolume]» per btrfs.
dischi_del_percorso() {
	local s
	s=$(findmnt -nro SOURCE -T "$R$1" 2>/dev/null) && s=${s%%[*} && [[ $s == /dev/* ]] && dischi_di "$s"
}
# righe_conf: le righe backup_chiavetta del file di configurazione, senza spazi intorno a chiave e valore (di solito una o nessuna).
righe_conf() { sed -nE "s/^[[:space:]]*${CHIAVE}[[:space:]]*=[[:space:]]*(.*[^[:space:]])?[[:space:]]*\$/${CHIAVE} = \1/p" -- "$R$CONF"; }
montato_su() { findmnt -nro SOURCE --mountpoint "$R$PUNTO" 2>/dev/null | tail -n 1 || true; }
driver_pronto() { awk -v t="$1" '$NF == t {trovato = 1} END {exit !trovato}' "$R/proc/filesystems"; }

if [[ $# -eq 0 ]]; then
	elenca
	exit 0
fi
[[ $# -eq 1 && -n $1 && $1 != -* ]] || { printf 'uso: sudo %s [UUID]\n' "$0" >&2; exit 2; }
ID=$1

# 1. I controlli. Da qui alla parte 2 non si scrive niente.
[[ ${CHIAVETTA_UID:-$(id -u)} == 0 ]] || rifiuta "va lanciato da root (sudo $0 …)"
[[ $ID =~ ^[A-Za-z0-9-]+$ ]] || rifiuta "«$ID» non è un UUID: prendilo dall'elenco (sudo $0)"
for c in lsblk findmnt systemctl systemd-escape runuser modprobe; do
	command -v "$c" >/dev/null || rifiuta "manca il comando $c"
done
riga=$(getent passwd "$UTENTE") || rifiuta "manca l'utente $UTENTE: prima va lanciato posa.sh"
IFS=: read -r _ _ uid gid _ <<<"$riga"
[[ $uid =~ ^[1-9][0-9]*$ && $gid =~ ^[1-9][0-9]*$ ]] || rifiuta "l'utente $UTENTE ha uid $uid e gid $gid: non va bene"
for u in gestrip.service gestrip-notte.service; do
	[[ -f $R$SYSTEMD/$u ]] || rifiuta "manca $SYSTEMD/$u: prima va lanciato posa.sh"
	grep -Eq "^ReadWritePaths=(.* )?-$PUNTO( .*)?\$" -- "$R$SYSTEMD/$u" ||
		rifiuta "$SYSTEMD/$u non può scrivere in $PUNTO: è di una versione vecchia. Rilancia posa.sh con la cartella deploy/ nuova"
done
[[ -f $R$CONF && ! -L $R$CONF ]] || rifiuta "$CONF manca o non è un file normale: vedi deploy/README.md, «Se manca il file di configurazione»"
[[ ! -L $R$SYSTEMD/$UNITA ]] || rifiuta "$SYSTEMD/$UNITA è un collegamento simbolico (forse un'unità mascherata): non lo sostituisco"
[[ ! -e $R$SYSTEMD/$UNITA || -f $R$SYSTEMD/$UNITA ]] || rifiuta "$SYSTEMD/$UNITA c'è ma non è un file"
if [[ -e $R/etc/fstab ]] && awk -v p="$PUNTO" '$1 !~ /^#/ && $2 == p {trovato = 1} END {exit !trovato}' "$R/etc/fstab"; then
	rifiuta "/etc/fstab monta già qualcosa in $PUNTO: togli quella riga, poi rilancia"
fi
aggiungi=1
righe=$(righe_conf)
if [[ -n $righe ]]; then
	[[ $righe == "$CHIAVE = $PUNTO" ]] ||
		rifiuta "in $CONF c'è «${righe//$'\n'/», «}», ma GestRip può scrivere solo in $PUNTO: lascia una sola riga, $CHIAVE = $PUNTO, poi rilancia"
	aggiungi=0
fi

# La chiavetta: una sola con quell'UUID, di un formato previsto, su un disco che non è quello del sistema o dei dati.
trovati=$(lsblk -nrpo UUID,FSTYPE,NAME | awk -v u="$ID" '$1 == u {print $2, $3}' | sort -u)
[[ -n $trovati ]] || rifiuta "non vedo nessun file system con UUID $ID: la chiavetta è inserita? L'elenco: sudo $0"
[[ $trovati != *$'\n'* ]] || rifiuta "ci sono più file system con UUID $ID (una copia della chiavetta?): lascia inserita solo quella giusta"
read -r formato dispositivo <<<"$trovati"
case $formato in
exfat | ext4) tipo=$formato ;;
ntfs) tipo=ntfs3 ;; # il driver del kernel, per nome: «ntfs» sceglierebbe ntfs-3g
*) rifiuta "$dispositivo è in formato «$formato»: servono exFAT (consigliato), ext4 o NTFS. Io non formatto" ;;
esac
[[ $(readlink -f -- "$R/dev/disk/by-uuid/$ID") == "$(readlink -f -- "$R$dispositivo")" ]] ||
	rifiuta "/dev/disk/by-uuid/$ID non porta a $dispositivo: togli e rimetti la chiavetta, poi rilancia"
suoi=$(dischi_di "$dispositivo")
[[ -n $suoi ]] || rifiuta "non riesco a capire su quale disco sta $dispositivo: non lo uso per i backup"
for p in / /boot "$DATI"; do
	[[ -e $R$p ]] || continue
	altri=$(dischi_del_percorso "$p") || altri=""
	[[ -n $altri ]] || rifiuta "non riesco a capire su quale disco sta $p: non posso garantire che la chiavetta sia un disco diverso"
	[[ -z $(comm -12 <(printf '%s\n' "$suoi") <(printf '%s\n' "$altri")) ]] ||
		rifiuta "$dispositivo sta sullo stesso disco di $p: se quel disco si rompe si perdono anche i backup"
done
[[ $(lsblk -dnro RO -- "$dispositivo") == 0 ]] || rifiuta "$dispositivo è in sola lettura (un interruttore sulla chiavetta?)"
# Il driver: un kernel ridotto, come quello di molte macchine virtuali, può non averlo. Caricare un modulo non lascia niente.
if ! driver_pronto "$tipo"; then
	modprobe -q -- "$tipo" 2>/dev/null || true
	driver_pronto "$tipo" || rifiuta "il kernel di questo PC ($(uname -r)) non ha il driver «$tipo», che serve per una chiavetta \
in formato $formato. Su una macchina virtuale di solito vuol dire che c'è un kernel ridotto: serve quello normale (su Ubuntu il pacchetto linux-generic, o i moduli aggiuntivi linux-modules-extra-$(uname -r) se ci sono). Poi rilancia"
fi

# Dove si monta. La cartella vuota resta di root: senza chiavetta è scrivibile nel servizio (ReadWritePaths), e solo il
# proprietario impedisce a GestRip di scrivere sul disco interno credendo di essere sulla chiavetta.
[[ -d $R/media && ! -L $R/media ]] || rifiuta "/media non è una cartella vera"
attuale=$(montato_su)
if [[ -n $attuale ]]; then
	[[ $(readlink -f -- "$R$attuale") == "$(readlink -f -- "$R$dispositivo")" ]] ||
		rifiuta "in $PUNTO è già montato $attuale. Se è la chiavetta vecchia: sudo systemctl stop '$UNITA', toglila, poi rilancia"
	[[ -f $R$SYSTEMD/$UNITA ]] || rifiuta "$dispositivo è già montata in $PUNTO, ma non da GestRip: smontala (sudo umount $PUNTO), poi rilancia"
elif [[ -L $R$PUNTO ]]; then
	rifiuta "$PUNTO è un collegamento simbolico: deve essere una cartella vera"
elif [[ -e $R$PUNTO ]]; then
	[[ -d $R$PUNTO ]] || rifiuta "$PUNTO c'è ma non è una cartella"
	s=$(stat -c '%U:%G:%a' -- "$R$PUNTO")
	[[ $s == root:root:755 ]] || rifiuta "$PUNTO è $s (proprietario:gruppo:permessi), atteso root:root:755: va sistemata a mano"
	[[ -z $(find "$R$PUNTO" -mindepth 1 -print -quit) ]] ||
		rifiuta "$PUNTO non è vuota, e lì non è montato niente: quei file stanno sul disco interno. Guardali e spostali, poi rilancia"
fi
altrove=$(findmnt -nro TARGET -S "$dispositivo" 2>/dev/null | grep -Fxv -- "$R$PUNTO" || true)
[[ -z $altrove ]] || rifiuta "$dispositivo è già montata in ${altrove//$'\n'/, }: smontala (sudo umount $dispositivo), poi rilancia"

# 2. Le scritture. Prima il montaggio, poi la prova, e la configurazione solo se la prova è riuscita.
opzioni=nofail,nosuid,nodev,noexec
[[ $tipo == ext4 ]] || opzioni+=,uid=$uid,gid=$gid,fmask=0177,dmask=0077
gancio=$(systemd-escape -p --suffix=device "/dev/disk/by-uuid/$ID")
unita="# Scritto da deploy/chiavetta.sh (GestRip): la chiavetta dei backup. Per cambiarla si rilancia lo script. Motivi in deploy/README.md.
[Unit]
Description=GestRip: chiavetta dei backup
# Allo spegnimento l'ordine si inverte: prima si fermano GestRip e la notte, poi si smonta. Se la chiavetta manca non c'è niente da aspettare.
Before=gestrip.service gestrip-notte.service

[Mount]
What=/dev/disk/by-uuid/$ID
Where=$PUNTO
Type=$tipo
Options=$opzioni
# Una chiavetta tolta mentre un file è aperto si stacca lo stesso, e quella rimessa si vede.
LazyUnmount=yes
# Un montaggio che non finisce tiene fermo l'avvio di GestRip due volte tanto (prima lo ferma, poi lo uccide).
TimeoutSec=30s

[Install]
WantedBy=$gancio
"
if [[ ! -e $R$PUNTO ]]; then
	mkdir -m 0755 -- "$R$PUNTO"
	log "$PUNTO: creata (root, vuota)"
fi
avvia=start
if [[ -f $R$SYSTEMD/$UNITA ]] && cmp -s -- "$R$SYSTEMD/$UNITA" <(printf '%s' "$unita"); then
	log "$SYSTEMD/$UNITA: già fatto"
else
	rm -f -- "$R$SYSTEMD/$UNITA.chiavetta-tmp"
	printf '%s' "$unita" >"$R$SYSTEMD/$UNITA.chiavetta-tmp"
	mv -T -- "$R$SYSTEMD/$UNITA.chiavetta-tmp" "$R$SYSTEMD/$UNITA"
	log "$SYSTEMD/$UNITA: scritto"
	[[ -z $attuale ]] || avvia=restart # già montata con le righe di prima
fi
systemctl daemon-reload || fallito "systemd non rilegge le unità"
# reenable e non enable: toglie anche l'aggancio alla chiavetta di prima.
systemctl reenable "$UNITA" || fallito "l'unità di montaggio non si abilita"
systemctl "$avvia" "$UNITA" || fallito "$dispositivo non si monta (il motivo: journalctl -u '$UNITA'). Un NTFS non chiuso bene va prima \
aperto e rimosso in sicurezza da Windows"
attuale=$(montato_su)
[[ -n $attuale && $(readlink -f -- "$R$attuale") == "$(readlink -f -- "$R$dispositivo")" ]] ||
	fallito "in $PUNTO risulta montato «$attuale» e non $dispositivo"
if [[ $tipo == ext4 ]]; then # solo la cartella principale: i file che ci sono restano come sono
	{ chown "$uid:$gid" -- "$R$PUNTO" && chmod 0700 -- "$R$PUNTO"; } || fallito "non riesco a dare la chiavetta all'utente $UTENTE"
fi
# shellcheck disable=SC2016 # $1 e $f li espande la sh di dentro
runuser -u "$UTENTE" -- sh -c 'f=$(mktemp "$1/.gestrip-prova-XXXXXX") && echo prova >"$f" && sync "$f" && grep -qx prova "$f" && rm "$f"' _ "$R$PUNTO" ||
	fallito "l'utente $UTENTE non riesce a scrivere sulla chiavetta (se è rimasto un file .gestrip-prova-…, si può togliere)"
log "$dispositivo ($formato) è montata in $PUNTO e GestRip ci può scrivere"

if ((aggiungi)); then
	# Una copia con lo stesso proprietario e gli stessi permessi, la riga in più, e una rinomina: a metà resta il file vecchio intero.
	{ rm -f -- "$R$NUOVO" && cp -a -- "$R$CONF" "$R$NUOVO" &&
		{ [[ -z $(tail -c 1 -- "$R$NUOVO") ]] || printf '\n' >>"$R$NUOVO"; } &&
		printf '%s = %s\n' "$CHIAVE" "$PUNTO" >>"$R$NUOVO" &&
		sync -- "$R$NUOVO" && mv -T -- "$R$NUOVO" "$R$CONF"; } || fallito "non riesco ad aggiungere la riga $CHIAVE a $CONF"
	sync -- "$R${CONF%/*}" || log "ATTENZIONE: la riga è scritta, ma il disco non conferma: se il PC si spegne adesso va ricontrollata"
	log "$CONF: aggiunta la riga $CHIAVE = $PUNTO"
	log "prossimo passo: metti da parte una copia di quel file fuori dal PC, poi, a negozio chiuso, sudo systemctl restart gestrip"
else
	log "$CONF: già fatto ($CHIAVE = $PUNTO)"
fi
log "poi, in GestRip: Impostazioni → Backup → «Esegui adesso»"
