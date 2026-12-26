#!/usr/bin/env python3
"""Serve il modello BERT NER dei dettati al Go nel formato corto della D-103 (slice 220, D-212).

    python -I tools/bert-ner/servi.py --modello CARTELLA --porta N

Ascolta solo su 127.0.0.1. POST /v1/chat/completions come un server compatibile OpenAI: dall'ultimo messaggio
dell'utente (quello di assist.Domanda: «Oggi: <giorno> GG/MM/AAAA\\nDettato: <testo>») prende il dettato, lo dà a
BERT e risponde con content = un oggetto JSON con le sole chiavi corte che BERT trova (n o b d c p a x); `{}` se
non trova niente. GET /health dice {"status":"ok"} (il server ascolta solo dopo aver caricato il modello).

La logica (etichette → chiavi, unisci, cap) è quella di ner.py e traduttore_ner.py dello standalone, copiata
qui; torch e transformers si importano solo in carica_modello, così i test girano senza. Il testo dei dettati
non va mai nel log: solo metodo, percorso, stato e durata.
"""
import argparse
import json
import os
import re
import sys
import threading
import time
import uuid
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlsplit

# Etichette BIO del modello, nell'ordine dell'addestramento (ner.py: TIPI, ETICHETTE).
TIPI = ["NOME", "COGNOME", "OREF", "BUSTA", "BCLI", "DESCR", "PREV", "ACC", "CONS", "NOTA"]
ETICHETTE = ["O"] + [f"{p}-{t}" for t in TIPI for p in ("B", "I")]

MASSIMO_CORPO = 1 << 20  # byte: il Go accetta dettati fino a 5000 grafemi (DettatoMassimo), con margine
MASSIMO_DA_SCARTARE = 4 << 20  # un corpo troppo grande fino a qui si legge e si butta prima del 413
ATTESA_SOCKET = 15.0  # secondi: un client lento non tiene occupato il server
FILI = 4  # thread di torch (solo CPU)
MASSIMI_TOKEN = 128  # come ner.estrai: il dettato oltre i 128 token BERT non lo vede


class ErroreRichiesta(Exception):
    """Una richiesta da rifiutare con lo stato HTTP e un messaggio che non contiene il dettato."""

    def __init__(self, stato, messaggio):
        super().__init__(messaggio)
        self.stato = stato
        self.messaggio = messaggio


# --- Logica pura (copiata da ner.py e traduttore_ner.py) -------------------------------------------------


def campi_da_etichette(testo, offset, etichette):
    """La parte di ner.estrai dopo l'argmax: dagli offset dei token e dalle etichette i pezzi per tipo.

    Un token di offset vuoto (speciale) o «O» non conta; un I- dello stesso tipo, o un B- dello stesso tipo
    attaccato al pezzo prima senza spazio (sottoparola), continua il pezzo. I pezzi perdono spazi, virgole e
    punti ai bordi."""
    pezzi = []  # [tipo, inizio, fine]
    for (a, b), lab in zip(offset, etichette):
        if a == b or lab == "O":
            continue
        tipo = lab[2:]
        if pezzi and pezzi[-1][0] == tipo and (lab.startswith("I-") or not testo[pezzi[-1][2]:a].strip()):
            pezzi[-1][2] = b
        else:
            pezzi.append([tipo, a, b])
    campi = {}
    for tipo, a, b in pezzi:
        campi.setdefault(tipo, []).append(testo[a:b].strip(" ,."))
    return campi


def cap(s):
    """ner.cap: maiuscola la prima lettera delle parole che cominciano minuscole, spazi ridotti a uno."""
    return " ".join(w[:1].upper() + w[1:] if w[:1].islower() else w for w in s.split())


def unisci(testo, pezzi):
    """traduttore_ner.unisci: ricompone i pezzi DESCR. Fra due pezzi separati solo da punteggiatura rimette il
    testo originale («rotto. Sostituire»), altrimenti uno spazio (BERT v5 spezza la descrizione sui punti)."""
    out, pos, fine = "", 0, None
    for p in pezzi:
        i = testo.find(p, pos)
        if i < 0:
            return " ".join(pezzi)
        if fine is not None:
            gap = testo[fine:i]
            out += gap if gap.strip() and re.fullmatch(r"[\s,.;:]*", gap) else " "
        out += p
        pos = fine = i + len(p)
    return out


IMPORTO_RE = re.compile(r"(?<![\d.,])\d{1,2}\.\d{3}(?:,\d{1,2})?(?![\d]|[.,]\d)"
                        r"|(?<![\d.,])\d+[.,]\d{1,2}(?![\d]|[.,]\d)|\d+")


def importi(pezzo):
    """traduttore_ner.importi (D-240): gli importi come li accetta il campo del preventivo, «18,50» e «18.50» → «18,50»,
    «1.200» → «1200». Quello che non è un importo riconosciuto resta spezzato in gruppi di cifre («150.000» → 150 e
    000), come nello standalone."""
    return [re.sub(r"\.(?=\d{3}(?!\d))", "", n).replace(".", ",") for n in IMPORTO_RE.findall(pezzo)]


def chiavi_corte(campi, testo):
    """traduttore_ner.chiedi senza il modello: dai pezzi per etichetta le chiavi corte della D-103, solo
    quelle con un valore. «c» viene solo dal pezzo CONS (mai dalla data di oggi)."""
    r = {}

    def num(k):
        return re.findall(r"\d+", campi[k][0]) if campi.get(k) else []

    if campi.get("BCLI"):
        n = num("BCLI")
        r["n"] = f"busta cliente {n[0]}" if n else ""
    elif campi.get("NOME") or campi.get("COGNOME"):
        r["n"] = cap(" ".join(campi.get("NOME", [])[:1] + campi.get("COGNOME", [])[:1]))
    if campi.get("OREF"):
        r["o"] = campi["OREF"][0]
    if num("BUSTA"):
        r["b"] = num("BUSTA")[0]
    if campi.get("DESCR"):
        r["d"] = unisci(testo, campi["DESCR"])
    prev, acc = importi(campi.get("PREV", [""])[0]), importi(campi.get("ACC", [""])[0])
    if prev:
        r["p"] = "/".join(prev[:2])
    if acc:
        r["a"] = acc[0]
    if campi.get("CONS"):
        r["c"] = campi["CONS"][0]
    if campi.get("NOTA"):
        r["x"] = "; ".join(campi["NOTA"])
    return {k: v for k, v in r.items() if v}


def contenuto(campi, testo):
    """Il content della risposta: JSON compatto, lettere accentate come sono."""
    return json.dumps(chiavi_corte(campi, testo), ensure_ascii=False, separators=(",", ":"))


def dettato_da(messaggio):
    """Il dettato dal messaggio dell'utente di assist.Domanda: il testo dopo «Dettato: » (anche su più righe),
    senza spazi ai bordi. Le righe prima («Oggi: …») non contano. Senza una riga che comincia con «Dettato:»
    è un errore: non si indovina."""
    righe = messaggio.split("\n")
    for i, riga in enumerate(righe):
        if riga.startswith("Dettato:"):
            return "\n".join([riga[len("Dettato:"):]] + righe[i + 1:]).strip()
    raise ErroreRichiesta(400, "manca la riga «Dettato:» nel messaggio dell'utente")


def dettato_dal_corpo(corpo):
    """Il dettato dall'ultimo messaggio con ruolo user di un corpo /v1/chat/completions."""
    try:
        dati = json.loads(corpo.decode("utf-8"))
    except (UnicodeDecodeError, ValueError, RecursionError):  # RecursionError: JSON annidato troppo a fondo
        raise ErroreRichiesta(400, "il corpo non è JSON") from None
    msgs = dati.get("messages") if isinstance(dati, dict) else None
    if not isinstance(msgs, list):
        raise ErroreRichiesta(400, "mancano i messaggi")
    utente = [m for m in msgs if isinstance(m, dict) and m.get("role") == "user"]
    if not utente:
        raise ErroreRichiesta(400, "nessun messaggio dell'utente")
    testo = utente[-1].get("content")
    if not isinstance(testo, str):
        raise ErroreRichiesta(400, "il messaggio dell'utente non è un testo")
    return dettato_da(testo)


def lunghezza_da(v):
    """Il Content-Length: solo cifre ASCII (niente segno, niente cifre Unicode che int() accetterebbe o che
    isdigit() lascerebbe passare). Senza intestazione 411."""
    if v is None:
        raise ErroreRichiesta(411, "manca Content-Length")
    if not re.fullmatch(r"[0-9]+", v.strip()):
        raise ErroreRichiesta(400, "Content-Length non valido")
    return int(v.strip())


def host_valido(host, porta):
    """DNS rebinding: si risponde solo se l'intestazione Host è 127.0.0.1:<porta> o localhost:<porta>."""
    return host in (f"127.0.0.1:{porta}", f"localhost:{porta}")


def risposta_openai(testo, nome, ora):
    """La risposta nel formato di /v1/chat/completions."""
    return {"id": "chatcmpl-" + uuid.uuid4().hex, "object": "chat.completion", "created": int(ora), "model": nome,
            "choices": [{"index": 0, "finish_reason": "stop", "message": {"role": "assistant", "content": testo}}],
            "usage": {"prompt_tokens": 0, "completion_tokens": 0, "total_tokens": 0}}


def nome_del_modello(cartella):
    """Il nome nel campo model: la cartella del modello, o quella sopra se si chiama «finale»."""
    p = os.path.normpath(os.path.abspath(cartella))
    if os.path.basename(p) == "finale":
        p = os.path.dirname(p)
    return os.path.basename(p)


# --- Server HTTP -------------------------------------------------------------------------------------------


def log_su_stderr(riga):
    print(riga, file=sys.stderr, flush=True)


def crea_server(porta, estrai, nome, attesa_socket=ATTESA_SOCKET, log=log_su_stderr):
    """Il server su 127.0.0.1:porta (0: una porta effimera). estrai(dettato) dà i pezzi per etichetta, come
    ner.estrai; si chiama una volta alla volta (un lucchetto: il modello non si usa da due fili). log riceve
    una riga per richiesta: ora, metodo, percorso, stato, durata."""
    lucchetto = threading.Lock()

    def _scrivi_log(metodo, percorso, stato, inizio):
        # Solo il percorso noto, mai la query o un percorso inventato dal client (potrebbe portare testo).
        if percorso not in ("/v1/chat/completions", "/health"):
            percorso = "(altro)"
        log(f"{time.strftime('%H:%M:%S')} {metodo} {percorso} {stato} {time.monotonic() - inizio:.2f}s")

    class Gestore(BaseHTTPRequestHandler):
        timeout = attesa_socket  # socket.settimeout della connessione (StreamRequestHandler.setup)
        server_version = "gestrip-bert-ner"
        sys_version = ""

        def log_message(self, fmt, *args):  # niente righe con la richiesta (porterebbero il percorso intero)
            pass

        def log_error(self, fmt, *args):  # idem: «Bad request syntax (…)» ripeterebbe quello che ha mandato
            pass

        def rispondi(self, stato, obj):
            b = json.dumps(obj, ensure_ascii=False, separators=(",", ":")).encode()
            self.send_response(stato)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(b)))
            self.send_header("Connection", "close")
            self.end_headers()
            self.wfile.write(b)
            self.close_connection = True

        def host_buono(self):
            if host_valido(self.headers.get("Host"), self.server.server_address[1]):
                return True
            self.rispondi(403, {"error": {"message": "Host non ammesso", "type": "invalid_request_error"}})
            return False

        def do_GET(self):
            inizio, percorso = time.monotonic(), urlsplit(self.path).path
            if not self.host_buono():
                stato = 403
            elif self.path == "/health":
                stato = 200
                self.rispondi(200, {"status": "ok"})
            else:
                stato = 404
                self.rispondi(404, {"error": "non trovato"})
            _scrivi_log("GET", percorso, stato, inizio)

        def do_POST(self):
            inizio, percorso = time.monotonic(), urlsplit(self.path).path
            try:
                stato = self._post()
            except Exception as e:  # noqa: BLE001 - rete di sicurezza: il tipo dell'errore, mai il testo
                stato = 500
                try:
                    self.rispondi(500, {"error": {"message": "errore interno: " + type(e).__name__, "type": "server_error"}})
                except OSError:
                    self.close_connection = True
            if stato:
                _scrivi_log("POST", percorso, stato, inizio)

        def _post(self):
            if not host_valido(self.headers.get("Host"), self.server.server_address[1]):
                self._scarta(self._lunghezza_o_niente())
                self.host_buono()
                return 403
            if self.path != "/v1/chat/completions":
                self._scarta(self._lunghezza_o_niente())
                self.rispondi(404, {"error": "non trovato"})
                return 404
            try:
                lunghezza = self._lunghezza()
                if lunghezza > MASSIMO_CORPO:
                    self._scarta(lunghezza)
                    raise ErroreRichiesta(413, f"corpo troppo grande (al più {MASSIMO_CORPO} byte)")
                corpo = self.rfile.read(lunghezza)
                if len(corpo) < lunghezza:
                    self.close_connection = True
                    return None  # il client ha chiuso a metà
                dettato = dettato_dal_corpo(corpo)
            except ErroreRichiesta as e:
                self.rispondi(e.stato, {"error": {"message": e.messaggio, "type": "invalid_request_error"}})
                return e.stato
            except OSError:  # tempo scaduto o connessione caduta mentre si legge il corpo
                self.close_connection = True
                return None
            try:
                if dettato:
                    with lucchetto:
                        campi = estrai(dettato)
                else:
                    campi = {}
                testo = contenuto(campi, dettato)
            except Exception as e:  # noqa: BLE001 - il tipo dell'errore sì, il testo no (può citare il dettato)
                self.rispondi(502, {"error": {"message": "errore del modello: " + type(e).__name__, "type": "server_error"}})
                return 502
            self.rispondi(200, risposta_openai(testo, nome, time.time()))
            return 200

        def _lunghezza(self):
            return lunghezza_da(self.headers.get("Content-Length"))

        def _lunghezza_o_niente(self):
            try:
                return self._lunghezza()
            except ErroreRichiesta:
                return 0

        def _scarta(self, n):
            # Legge e butta il corpo (fino a MASSIMO_DA_SCARTARE), così il client riceve la risposta invece di
            # una connessione chiusa mentre ancora manda. Oltre, si chiude e basta.
            if n > MASSIMO_DA_SCARTARE:
                return
            while n > 0:
                b = self.rfile.read(min(n, 65536))
                if not b:
                    return
                n -= len(b)

    class Server(ThreadingHTTPServer):
        daemon_threads = True

    return Server(("127.0.0.1", porta), Gestore)


# --- Modello vero (torch) ----------------------------------------------------------------------------------


def carica_modello(cartella):
    """Carica tokenizer e modello dalla cartella (sola lettura, niente rete, solo CPU, 4 thread) e dà la
    funzione estrai(dettato) → pezzi per etichetta, come ner.estrai."""
    os.environ["CUDA_VISIBLE_DEVICES"] = ""
    os.environ["HF_HUB_OFFLINE"] = "1"
    os.environ["TRANSFORMERS_OFFLINE"] = "1"
    import torch
    from transformers import AutoModelForTokenClassification, AutoTokenizer

    torch.set_num_threads(FILI)
    tok = AutoTokenizer.from_pretrained(cartella, local_files_only=True)
    mod = AutoModelForTokenClassification.from_pretrained(cartella, local_files_only=True).to("cpu").eval()
    controlla_etichette(mod.config.id2label)

    def estrai(testo):
        enc = tok(testo, return_offsets_mapping=True, return_tensors="pt", truncation=True, max_length=MASSIMI_TOKEN)
        off = enc.pop("offset_mapping")[0].tolist()
        with torch.no_grad():
            pred = mod(**enc).logits[0].argmax(-1).tolist()
        return campi_da_etichette(testo, off, [ETICHETTE[p] for p in pred])

    return estrai


def controlla_etichette(id2label):
    """Le etichette del modello devono essere quelle di ner.py, nello stesso ordine: altrimenti l'argmax
    darebbe tipi sbagliati senza errori."""
    trovate = [id2label.get(i, id2label.get(str(i))) for i in range(len(id2label))]
    if trovate != ETICHETTE:
        raise SystemExit(f"servi: le etichette del modello non sono quelle attese ({len(trovate)} invece di {len(ETICHETTE)} "
                         "o in un altro ordine)")


def porta_valida(s):
    try:
        n = int(s)
    except ValueError:
        raise argparse.ArgumentTypeError("non è un numero") from None
    if not 1 <= n <= 65535:
        raise argparse.ArgumentTypeError("fuori da 1-65535")
    return n


def argomenti(argv):
    p = argparse.ArgumentParser(description="Serve il BERT NER dei dettati su 127.0.0.1 nel formato corto (D-103).")
    p.add_argument("--modello", required=True, help="cartella del modello (config.json, model.safetensors, tokenizer)")
    p.add_argument("--porta", required=True, type=porta_valida, help="porta su 127.0.0.1")
    return p.parse_args(argv)


def main(argv=None):
    a = argomenti(sys.argv[1:] if argv is None else argv)
    if not os.path.isfile(os.path.join(a.modello, "config.json")):
        raise SystemExit(f"servi: {a.modello} non ha config.json")
    t0 = time.monotonic()
    estrai = carica_modello(a.modello)
    srv = crea_server(a.porta, estrai, nome_del_modello(a.modello))
    print(f"servi: modello caricato in {time.monotonic() - t0:.1f}s, in ascolto su 127.0.0.1:{a.porta}",
          file=sys.stderr, flush=True)
    try:
        srv.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        srv.server_close()


if __name__ == "__main__":
    main()
