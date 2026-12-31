#!/usr/bin/env bash
# chiavetta.sh (slice 230, D-303): il montaggio fisso della chiavetta dei backup in /media/gestrip-backup. Si lancia con sudo,
# dopo posa.sh:
#
#   sudo deploy/chiavetta.sh          elenca i file system che vede, e non cambia niente
#   sudo deploy/chiavetta.sh UUID     prepara il montaggio di quella chiavetta (l'UUID è nell'elenco)
#
# NON formatta e NON cancella niente: la chiavetta arriva già formattata. La riconosce dall'UUID del file system, mai
# dall'etichetta: una chiavetta qualunque con lo stesso nome non diventa quella dei backup. Scrive l'unità di montaggio, agganciata
# al dispositivo (si monta ogni volta che la chiavetta compare; se manca, l'accensione non aspetta), e un servizio che la monta all'accensione se
# è già inserita (slice 230b, D-304). Prova a scriverci come utente gestrip e solo alla fine aggiunge backup_chiavetta ad apparecchio.conf, se
# quella riga non c'è.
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
AVVIO=gestrip-chiavetta-avvio.service
SYSTEMD=/etc/systemd/system
CONF=/etc/gestrip/apparecchio.conf
DATI=/var/lib/gestrip
CHIAVE=backup_chiavetta
MASSIMO_CONF=16384 # massimoFile in internal/apparecchio: oltre, GestRip non legge il file e non parte
FIRMA='# Scritto da deploy/chiavetta.sh (GestRip)'

# I file preparati accanto, se ci si ferma a metà: solo quelli di questo lancio.
nuova_unita='' nuova_conf=''
trap 'rm -f -- ${nuova_unita:+"$nuova_unita"} ${nuova_conf:+"$nuova_conf"}' EXIT

log() { printf 'chiavetta: %s\n' "$*"; }
rifiuta() { printf 'chiavetta: RIFIUTO: %s\nchiavetta: non ho cambiato niente.\n' "$*" >&2; exit 1; }
# fallito: dopo la prima scrittura. Guarda che cosa è rimasto davvero, e dice come si toglie.
fallito() {
	trap '' INT TERM HUP
	printf 'chiavetta: NON RIUSCITO: %s\n' "$*" >&2
	printf 'chiavetta: sulla chiavetta non ho cancellato niente. Sistemato il problema puoi rilanciare lo stesso comando.\n' >&2
	[[ -z $padrone_cambiato ]] || printf "chiavetta: la cartella principale della chiavetta può essere già dell'utente %s, permessi 0700.\n" "$UTENTE" >&2
	local q u nomi='' file=''
	for u in "$UNITA" "$AVVIO"; do
		if [[ $uguali == *" $u "* ]]; then
			printf "chiavetta: %s c'era già, uguale: non l'ho cambiato.\n" "$SYSTEMD/$u" >&2
		elif cmp -s -- <(testo_di "$u") "$R$SYSTEMD/$u" 2>/dev/null; then
			nomi+=" '$u'" file+=" '$SYSTEMD/$u'"
		else
			printf 'chiavetta: %s non è cambiato.\n' "$SYSTEMD/$u" >&2
		fi
	done
	if [[ -n $nomi ]]; then
		cat >&2 <<-FINE
			chiavetta: su questo PC è rimasto quello che ho scritto adesso. Per toglierlo:
			  sudo systemctl disable --now$nomi
			  sudo rm$file
			  sudo systemctl daemon-reload
		FINE
		[[ -z $di_prima || $di_prima == "$ID" ]] || printf 'chiavetta: per tornare alla chiavetta di prima: sudo %s %s\n' "$0" "$di_prima" >&2
	fi
	printf 'chiavetta: la cartella vuota %s può restare.\n' "$PUNTO" >&2
	if ! q=$(righe_conf); then
		printf 'chiavetta: non riesco a rileggere %s: controlla se la riga %s è stata aggiunta.\n' "$CONF" "$CHIAVE" >&2
	elif ((aggiungi)) && [[ -n $q ]]; then
		printf 'chiavetta: in %s la riga %s è già stata aggiunta.\n' "$CONF" "$CHIAVE" >&2
	else
		printf 'chiavetta: %s non è cambiato.\n' "$CONF" >&2
	fi
	exit 1
}

elenca() {
	log "file system che vedo su questo PC (non cambio niente):"
	lsblk -o NAME,SIZE,TYPE,FSTYPE,LABEL,UUID,MOUNTPOINT,MODEL
	log "trova la chiavetta dei backup dalla grandezza e dal modello, poi: sudo $0 UUID"
}

# dischi_di DISPOSITIVO: i dischi interi su cui sta, uno per riga (vuoto se non si sa).
dischi_di() { lsblk -nrspo NAME,TYPE -- "$1" 2>/dev/null | awk '$2 == "disk" {print $1}' | sort -u; }
# dischi_del_percorso P: i dischi del file system che contiene P. findmnt scrive «/dev/x[/sottovolume]» per btrfs, e un btrfs può stare
# su più dischi: contano tutti, e se ne manca uno non si sa (come membriBtrfs in internal/backup).
dischi_del_percorso() {
	local s f b m d n=0 k=0
	s=$(findmnt -nro SOURCE -T "$R$1") && f=$(findmnt -nro FSTYPE -T "$R$1") || return 1
	s=${s%%[*}
	[[ $s == /dev/* ]] || return 1
	if [[ $f != btrfs ]]; then
		dischi_di "$s"
		return
	fi
	b=$(findmnt -nro UUID -T "$R$1") && [[ -n $b ]] || return 1
	b=$R/sys/fs/btrfs/$b
	for m in "$b"/devinfo/*; do
		[[ $(cat -- "$m/missing") == 0 ]] || return 1
		n=$((n + 1))
	done
	for m in "$b"/devices/*; do
		d=$(dischi_di "/dev/${m##*/}") && [[ -n $d ]] || return 1
		printf '%s\n' "$d"
		k=$((k + 1))
	done
	((n == k))
}
# righe_conf: le righe del file di configurazione con backup_chiavetta nella chiave, che non sono commenti, senza spazi intorno a chiave e valore (di solito una
# o nessuna). Una riga scritta in un modo che qui non si capisce esce com'è, e viene rifiutata: GestRip potrebbe leggerla.
righe_conf() {
	sed -nE "/^[[:space:]]*#/d; /^[^=]*${CHIAVE}/{s/^[[:space:]]*${CHIAVE}[[:space:]]*=[[:space:]]*(.*[^[:space:]])?[[:space:]]*\$/${CHIAVE} = \1/; p}" -- "$R$CONF"
}
# leggi_montaggi: chi è montato in PUNTO (numero e nome) e dove altro è montata la chiavetta. Conta il
# numero del dispositivo; per «altrove» anche il nome, perché ntfs-3g ha un numero suo.
leggi_montaggi() {
	local t
	t=$(findmnt -rno TARGET,MAJ:MIN,SOURCE) && [[ -n $t ]] || return 1
	li_numero=$(awk -v p="$R$PUNTO" '$1 == p {n = $2} END {print n}' <<<"$t") &&
		li_nome=$(awk -v p="$R$PUNTO" '$1 == p {n = $3} END {print n}' <<<"$t") &&
		altrove=$(awk -v p="$R$PUNTO" -v n="$numero" -v d="$dispositivo" '{sub(/\[.*/, "", $3)} $1 != p && (("x" $2) == ("x" n) || $3 == d) {print $1}' <<<"$t")
}
# montata_bene: quello che è già montato in PUNTO ha il formato e le opzioni dell'unità ed è scrivibile (può averlo montato qualcuno a mano, o
# l'unità di prima). Esce con 1 se è diverso, con 2 se non si riesce a leggere.
montata_bene() {
	local t o v m
	t=$(findmnt -nro FSTYPE --mountpoint "$R$PUNTO" | tail -n 1) && o=$(findmnt -nro OPTIONS --mountpoint "$R$PUNTO" | tail -n 1) && [[ -n $t && -n $o ]] || return 2
	[[ $t == "$tipo" ]] || return 1
	for v in rw ${opzioni//,/ }; do
		case $v in
		nofail) ;; # è solo di systemd
		fmask=* | dmask=*) # in ottale, con o senza zeri davanti
			m=,$o,
			[[ $m =~ ,${v%%=*}=([0-7]+), ]] && ((8#${BASH_REMATCH[1]} == 8#${v#*=})) || return 1
			;;
		*) [[ ,$o, == *,"$v",* ]] || return 1 ;;
		esac
	done
}
# sulla_chiavetta: entra nella cartella montata, controlla di essere davvero sulla chiavetta e lavora solo da lì dentro («.»). Se qualcuno
# la sfila in mezzo, i comandi falliscono sulla chiavetta: non finiscono mai sulla cartella del disco interno.
sulla_chiavetta() (
	cd -- "$R$PUNTO" && d=$(stat -c %d -- .) && [[ $d =~ ^[0-9]+$ ]] || exit 3
	[[ $(((d >> 8) & 0xfff)):$(((d & 0xff) | ((d >> 12) & 0xfff00))) == "$numero" ]] || exit 3
	if [[ $tipo == ext4 ]]; then # solo la cartella principale: i file che ci sono restano come sono
		chown "$uid:$gid" -- . && chmod 0700 -- . || exit 4
	fi
	# shellcheck disable=SC2016 # $f la espande la sh di dentro
	runuser -u "$UTENTE" -- sh -c 'f=$(mktemp ./.gestrip-prova-XXXXXX) && echo prova >"$f" && sync "$f" && grep -qx prova "$f" && rm "$f"' || exit 5
)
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
for c in lsblk findmnt systemctl systemd-escape runuser modprobe flock find awk sed cmp; do
	command -v "$c" >/dev/null || rifiuta "manca il comando $c"
done
# Uno alla volta: il lucchetto è sulla cartella delle unità, e non lascia file.
exec 9<"$R$SYSTEMD" || rifiuta "non leggo $SYSTEMD"
flock -n 9 || rifiuta "chiavetta.sh sta già lavorando in un'altra finestra: aspetta che finisca"
riga=$(getent passwd "$UTENTE") || rifiuta "manca l'utente $UTENTE: prima va lanciato posa.sh"
IFS=: read -r _ _ uid gid _ <<<"$riga"
[[ $uid =~ ^[1-9][0-9]*$ && $gid =~ ^[1-9][0-9]*$ ]] || rifiuta "l'utente $UTENTE ha uid $uid e gid $gid: non va bene"
for u in gestrip.service gestrip-notte.service; do
	[[ -f $R$SYSTEMD/$u ]] || rifiuta "manca $SYSTEMD/$u: prima va lanciato posa.sh"
	grep -Eq "^ReadWritePaths=(.* )?-$PUNTO( .*)?\$" -- "$R$SYSTEMD/$u" ||
		rifiuta "$SYSTEMD/$u non può scrivere in $PUNTO: è di una versione vecchia. Rilancia posa.sh con la cartella deploy/ nuova"
done
[[ -f $R$CONF && ! -L $R$CONF ]] || rifiuta "$CONF manca o non è un file normale: vedi deploy/README.md, «Se manca il file di configurazione»"
for u in "$UNITA" "$AVVIO"; do
	[[ ! -L $R$SYSTEMD/$u ]] || rifiuta "$SYSTEMD/$u è un collegamento simbolico (forse un'unità mascherata): non lo sostituisco"
	[[ ! -e $R$SYSTEMD/$u || -f $R$SYSTEMD/$u ]] || rifiuta "$SYSTEMD/$u c'è ma non è un file"
	[[ ! -e $R$SYSTEMD/$u ]] || grep -q "^$FIRMA" -- "$R$SYSTEMD/$u" || rifiuta "$SYSTEMD/$u non l'ho scritta io: guardala e spostala, poi rilancia"
done
di_prima=''
if [[ -f $R$SYSTEMD/$UNITA ]]; then
	di_prima=$(sed -n 's|^What=/dev/disk/by-uuid/||p' -- "$R$SYSTEMD/$UNITA") || rifiuta "non leggo $SYSTEMD/$UNITA"
fi
if [[ -e $R/etc/fstab ]]; then
	s=$(awk -v p="$PUNTO" '$1 !~ /^#/ {gsub(/\/(\.?\/)+/, "/", $2); sub(/\/\.?$/, "", $2); if ($2 == p) print "c"}' "$R/etc/fstab") || rifiuta "non leggo /etc/fstab"
	[[ -z $s ]] || rifiuta "/etc/fstab monta già qualcosa in $PUNTO: togli quella riga, poi rilancia"
fi
aggiungi=1
righe=$(righe_conf) || rifiuta "non leggo $CONF"
if [[ -n $righe ]]; then
	[[ $righe == "$CHIAVE = $PUNTO" ]] ||
		rifiuta "in $CONF c'è «${righe//$'\n'/», «}», ma GestRip può scrivere solo in $PUNTO: lascia una sola riga, $CHIAVE = $PUNTO, poi rilancia"
	aggiungi=0
else
	s=$(stat -c %s -- "$R$CONF") || rifiuta "non leggo $CONF"
	((s + ${#CHIAVE} + ${#PUNTO} + 5 <= MASSIMO_CONF)) || rifiuta "$CONF è troppo lungo: con una riga in più GestRip non lo leggerebbe. Togli dei commenti, poi rilancia"
fi

# La chiavetta: una sola con quell'UUID, di un formato previsto, su un disco che non è quello del sistema o dei dati.
trovati=$(lsblk -nrpo UUID,FSTYPE,NAME | awk -v u="$ID" '("x" $1) == ("x" u) {print $2, $3}' | sort -u) ||
	rifiuta "lsblk non mi dà l'elenco dei dischi"
[[ -n $trovati ]] || rifiuta "non vedo nessun file system con UUID $ID: la chiavetta è inserita? L'elenco: sudo $0"
[[ $trovati != *$'\n'* ]] || rifiuta "ci sono più file system con UUID $ID (una copia della chiavetta?): lascia inserita solo quella giusta"
read -r formato dispositivo <<<"$trovati"
case $formato in
exfat | ext4) tipo=$formato ;;
# Provato in CI: con ntfs3 un archivio già confermato non si trovava più dopo aver sfilato e rimesso la chiavetta. Con exFAT ed ext4 no.
ntfs) rifiuta "$dispositivo è in formato NTFS: se la chiavetta viene sfilata si può perdere anche un backup già riuscito. Serve exFAT (consigliato, si legge anche da Windows) o ext4. Io non formatto" ;;
*) rifiuta "$dispositivo è in formato «$formato»: serve exFAT (consigliato) o ext4. Io non formatto" ;;
esac
[[ $(readlink -f -- "$R/dev/disk/by-uuid/$ID") == "$(readlink -f -- "$R$dispositivo")" ]] ||
	rifiuta "/dev/disk/by-uuid/$ID non porta a $dispositivo: togli e rimetti la chiavetta, poi rilancia"
suoi=$(dischi_di "$dispositivo") || suoi=""
[[ -n $suoi ]] || rifiuta "non riesco a capire su quale disco sta $dispositivo: non lo uso per i backup"
for p in / /boot "$DATI"; do
	[[ -e $R$p ]] || continue
	altri=$(dischi_del_percorso "$p") || altri=""
	[[ -n $altri ]] || rifiuta "non riesco a capire su quale disco sta $p: non posso garantire che la chiavetta sia un disco diverso"
	while read -r d; do
		[[ $'\n'$altri$'\n' != *$'\n'"$d"$'\n'* ]] || rifiuta "$dispositivo sta sullo stesso disco di $p: se quel disco si rompe si perdono anche i backup"
	done <<<"$suoi"
done
[[ $(lsblk -dnro RO -- "$dispositivo") == 0 ]] || rifiuta "$dispositivo è in sola lettura (un interruttore sulla chiavetta?)"
numero=$(lsblk -dnro MAJ:MIN -- "$dispositivo") && numero=${numero// /} && [[ $numero =~ ^[0-9]+:[0-9]+$ ]] || rifiuta "non riesco a leggere il numero di $dispositivo"
# Il driver: un kernel ridotto, come quello di molte macchine virtuali, può non averlo. Caricare un modulo non lascia niente.
if ! driver_pronto "$tipo"; then
	modprobe -q -- "$tipo" 2>/dev/null || true
	driver_pronto "$tipo" || rifiuta "il kernel di questo PC ($(uname -r)) non ha il driver «$tipo», che serve per una chiavetta \
in formato $formato. Su una macchina virtuale di solito vuol dire che c'è un kernel ridotto: serve quello normale (su Ubuntu il pacchetto linux-generic, o i moduli aggiuntivi linux-modules-extra-$(uname -r) se ci sono). Poi rilancia"
fi

# Dove si monta. La cartella vuota resta di root: senza chiavetta è scrivibile nel servizio (ReadWritePaths), e solo il
# proprietario impedisce a GestRip di scrivere sul disco interno credendo di essere sulla chiavetta.
opzioni=nofail,nosuid,nodev,noexec
[[ $tipo == ext4 ]] || opzioni+=,uid=$uid,gid=$gid,fmask=0177,dmask=0077
avvia=start
[[ -d $R/media && ! -L $R/media ]] || rifiuta "/media non è una cartella vera"
leggi_montaggi || rifiuta "non riesco a leggere che cosa è montato"
montata=$li_numero
if [[ -n $montata ]]; then
	[[ $montata == "$numero" ]] ||
		rifiuta "in $PUNTO è già montato $li_nome. Se è la chiavetta vecchia: sudo systemctl stop '$UNITA', toglila, poi rilancia"
	[[ -f $R$SYSTEMD/$UNITA ]] || rifiuta "$dispositivo è già montata in $PUNTO, ma non da GestRip: smontala (sudo umount $PUNTO), poi rilancia"
	s=0
	montata_bene || s=$?
	case $s in
	0) ;;
	1) avvia=restart ;; # montata in un altro modo
	*) rifiuta "non riesco a leggere come è montata $PUNTO" ;;
	esac
elif [[ -L $R$PUNTO ]]; then
	rifiuta "$PUNTO è un collegamento simbolico: deve essere una cartella vera"
elif [[ -e $R$PUNTO ]]; then
	[[ -d $R$PUNTO ]] || rifiuta "$PUNTO c'è ma non è una cartella"
	s=$(stat -c '%U:%G:%a' -- "$R$PUNTO") || rifiuta "non leggo $PUNTO"
	[[ $s == root:root:755 ]] || rifiuta "$PUNTO è $s (proprietario:gruppo:permessi), atteso root:root:755: va sistemata a mano"
	s=$(find "$R$PUNTO" -mindepth 1 -print -quit) || rifiuta "non riesco a guardare dentro $PUNTO"
	[[ -z $s ]] ||
		rifiuta "$PUNTO non è vuota, e lì non è montato niente: quei file stanno sul disco interno. Guardali e spostali, poi rilancia"
fi
[[ -z $altrove ]] || rifiuta "$dispositivo è già montata in ${altrove//$'\n'/, }: smontala (sudo umount $dispositivo), poi rilancia"

# 2. Le scritture. Prima il montaggio, poi la prova, e la configurazione solo se la prova è riuscita.
gancio=$(systemd-escape -p --suffix=device "/dev/disk/by-uuid/$ID") || rifiuta "systemd-escape non risponde"
unita="$FIRMA: la chiavetta dei backup. Per cambiarla si rilancia lo script. Motivi in deploy/README.md.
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
# L'aggancio al dispositivo non basta all'accensione: con il disco cifrato la chiavetta compare mentre si aspetta la password, e per systemd
# dopo non «compare» più. Questo servizio parte sempre, e se la chiavetta c'è mette in coda lo stesso montaggio, che GestRip aspetta (Before= qui e lì).
# Se non c'è finisce subito. --no-block: il tempo massimo resta quello del montaggio, anche se partono tutti e due.
avvio="$FIRMA: monta la chiavetta dei backup che all'accensione è già inserita. Motivi in deploy/README.md.
[Unit]
Description=GestRip: chiavetta dei backup già inserita all'accensione
ConditionPathExists=/dev/disk/by-uuid/$ID
Before=gestrip.service gestrip-notte.service

[Service]
Type=oneshot
ExecStart=/usr/bin/systemctl start --no-block ${UNITA//\\/\\\\}
TimeoutStartSec=30s

[Install]
WantedBy=multi-user.target
"
# testo_di UNITÀ: quello che ci deve essere scritto.
testo_di() { if [[ $1 == "$UNITA" ]]; then printf '%s' "$unita"; else printf '%s' "$avvio"; fi; }
padrone_cambiato='' uguali=' '
# Quali c'erano già, uguali: si guarda prima di scrivere, perché un messaggio non dica mai di togliere quello che non ha scritto questo lancio.
for u in "$UNITA" "$AVVIO"; do
	[[ -f $R$SYSTEMD/$u ]] || continue
	c=0
	cmp -s -- "$R$SYSTEMD/$u" <(testo_di "$u") || c=$?
	case $c in
	0) uguali+="$u " ;;
	1) ;;
	*) rifiuta "non riesco a leggere $SYSTEMD/$u" ;;
	esac
done
trap 'fallito "interrotto"' INT TERM HUP
if [[ ! -e $R$PUNTO ]]; then
	mkdir -m 0755 -- "$R$PUNTO" || fallito "non riesco a creare $PUNTO"
	log "$PUNTO: creata (root, vuota)"
fi
for u in "$UNITA" "$AVVIO"; do
	if [[ $uguali == *" $u "* ]]; then
		log "$SYSTEMD/$u: già fatto"
	else
		{ nuova_unita=$(mktemp "$R$SYSTEMD/$u.chiavetta-XXXXXX") && testo_di "$u" >"$nuova_unita" && chmod 0644 -- "$nuova_unita" &&
			sync -- "$nuova_unita" && mv -T -- "$nuova_unita" "$R$SYSTEMD/$u"; } || fallito "non riesco a scrivere $SYSTEMD/$u"
		log "$SYSTEMD/$u: scritto"
	fi
done
systemctl daemon-reload || fallito "systemd non rilegge le unità"
# reenable e non enable: toglie anche l'aggancio alla chiavetta di prima.
systemctl reenable "$UNITA" "$AVVIO" || fallito "le unità non si abilitano: finché non rilanci, la chiavetta può non montarsi da sola"
systemctl "$avvia" "$UNITA" || fallito "$dispositivo non si monta (il motivo: journalctl -u '$UNITA')."
leggi_montaggi || fallito "non riesco a leggere che cosa è montato"
[[ $li_numero == "$numero" ]] || fallito "in $PUNTO risulta montato «$li_nome» e non $dispositivo"
[[ $tipo != ext4 ]] || padrone_cambiato=1
esito=0
sulla_chiavetta || esito=$?
case $esito in
0) ;;
3) fallito "$dispositivo non è più montata in $PUNTO: è stata tolta?" ;;
4) fallito "non riesco a dare la chiavetta all'utente $UTENTE" ;;
*) fallito "l'utente $UTENTE non riesce a scrivere sulla chiavetta (se è rimasto un file .gestrip-prova-…, si può togliere)" ;;
esac
{ leggi_montaggi && [[ $li_numero == "$numero" ]]; } || fallito "$dispositivo non è più montata in $PUNTO: è stata tolta?"
log "$dispositivo ($formato) è montata in $PUNTO e GestRip ci può scrivere"

if ((aggiungi)); then
	# Una copia con lo stesso proprietario e gli stessi permessi, la riga in più, e una rinomina: a metà resta il file vecchio intero.
	# La riga vuota davanti serve se il file non finisce con un a capo; GestRip la salta.
	{ nuova_conf=$(mktemp "$R$CONF.chiavetta-XXXXXX") && cp -aT -- "$R$CONF" "$nuova_conf" && printf '\n%s = %s\n' "$CHIAVE" "$PUNTO" >>"$nuova_conf" &&
		sync -- "$nuova_conf" && mv -T -- "$nuova_conf" "$R$CONF"; } || fallito "non riesco ad aggiungere la riga $CHIAVE a $CONF"
	sync -- "$R${CONF%/*}" || log "ATTENZIONE: la riga è scritta, ma il disco non conferma: se il PC si spegne adesso va ricontrollata"
	log "$CONF: aggiunta la riga $CHIAVE = $PUNTO"
	log "prossimo passo: metti da parte una copia di quel file fuori dal PC, poi, a negozio chiuso, sudo systemctl restart gestrip"
else
	log "$CONF: già fatto ($CHIAVE = $PUNTO)"
fi
log "poi, in GestRip: Impostazioni → Backup → «Esegui adesso»"
