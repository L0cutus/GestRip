"""Test di servi.py (slice 220, D-212): solo libreria standard, niente torch né transformers.

Si lanciano dalla radice del repo con
    python3 -I -B -m unittest discover -s tools/bert-ner -p 'test_*.py'
Il modello vero non serve: al server si dà un «modello finto», una funzione che dal dettato dà i pezzi per
etichetta come ner.estrai. Nomi, buste e dettati sono tutti inventati (repo pubblico).
"""
import http.client
import io
import json
import os
import socket
import sys
import threading
import time
import types
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import servi  # noqa: E402


def zitto(riga):
    pass


def domanda(dettato, giorno="giovedì 17/12/2026"):
    """Il messaggio come lo scrive assist.Domanda (internal/assist/scheda.go): «Oggi: <giorno> GG/MM/AAAA\\nDettato: <testo>»."""
    return "Oggi: " + giorno + "\nDettato: " + dettato


def corpo(contenuto, ruolo="user", altri=()):
    """Il corpo di Collegamento.Chiedi (internal/assist/modello.go): model, temperature 0, niente stream."""
    msgs = list(altri) + [{"role": ruolo, "content": contenuto}]
    return json.dumps({"model": "prova", "temperature": 0, "stream": False, "messages": msgs}).encode()


class Mappatura(unittest.TestCase):
    """Dalle etichette di BERT alle chiavi corte della D-103, come chiedi() di traduttore_ner.py."""

    def test_ogni_etichetta(self):
        testo = "Ugo inventato anello rotto. Sostituire la pietra, preventivo 120 150, acconto 30 euro, pronto venerdì"
        campi = {"NOME": ["Ugo"], "COGNOME": ["inventato"], "OREF": ["Oreficeria Prova"], "BUSTA": ["busta 412"],
                 "DESCR": ["anello rotto", "Sostituire la pietra"], "PREV": ["120 150"], "ACC": ["30 euro"],
                 "CONS": ["venerdì"], "NOTA": ["cliente fretta", "chiamare prima"]}
        self.assertEqual(servi.chiavi_corte(campi, testo), {
            "n": "Ugo Inventato", "o": "Oreficeria Prova", "b": "412", "d": "anello rotto. Sostituire la pietra",
            "p": "120/150", "a": "30", "c": "venerdì", "x": "cliente fretta; chiamare prima"})

    def test_bcli_prima_del_nome(self):
        campi = {"BCLI": ["busta cliente 77"], "NOME": ["Ugo"], "COGNOME": ["Inventato"]}
        self.assertEqual(servi.chiavi_corte(campi, "busta cliente 77 Ugo Inventato"), {"n": "busta cliente 77"})

    def test_bcli_senza_numero_non_da_nome(self):
        # Come il traduttore: con BCLI senza numero «n» è vuoto e sparisce, il NOME non si guarda.
        campi = {"BCLI": ["busta cliente"], "NOME": ["Ugo"]}
        self.assertEqual(servi.chiavi_corte(campi, "busta cliente Ugo"), {})

    def test_solo_nome_o_solo_cognome(self):
        self.assertEqual(servi.chiavi_corte({"NOME": ["ugo"]}, "ugo"), {"n": "Ugo"})
        self.assertEqual(servi.chiavi_corte({"COGNOME": ["de prova"]}, "de prova"), {"n": "De Prova"})
        # Solo il primo pezzo di ciascuno.
        self.assertEqual(servi.chiavi_corte({"NOME": ["ugo", "ada"], "COGNOME": ["rossetto", "x"]}, ""),
                         {"n": "Ugo Rossetto"})

    def test_numeri_estratti(self):
        campi = {"BUSTA": ["numero 12 e 13"], "PREV": ["da 80 a 100 o 120"], "ACC": ["lascia 20 e poi 10"]}
        self.assertEqual(servi.chiavi_corte(campi, ""), {"b": "12", "p": "80/100", "a": "20"})

    def test_importi(self):
        # D-240: come li accetta il campo del preventivo; «1.200» scritto così resterebbe solo testo, senza centesimi.
        for pezzo, atteso in {
            # decimali
            "18,50 euro": "18,50", "18.50 euro": "18,50", "18,50€": "18,50", "7,5": "7,5", "0,5": "0,5", "25,00": "25,00",
            # migliaia
            "1200": "1200", "1.200 euro": "1200", "12.000": "12000", "1.250,50": "1250,50",
            # coppie: i primi due
            "80/20": "80/20", "400/500 euro": "400/500", "da 80 a 100": "80/100", "80, 20": "80/20", "35,50/40": "35,50/40",
            "1.200/1.500 euro": "1200/1500", "18,50 o 20 o 30": "18,50/20",
            # limiti lasciati uguali allo standalone (docs/domande-aperte.md, voce 60)
            "150.000": "150/000", "1.200.000": "1/200", "80,20": "80,20", "18 euro e 50": "18/50",
        }.items():
            with self.subTest(pezzo=pezzo):
                self.assertEqual(servi.chiavi_corte({"PREV": [pezzo]}, ""), {"p": atteso})

    def test_importo_dell_acconto(self):
        for pezzo, atteso in {"50 euro": "50", "18,50 euro": "18,50", "12.50": "12,50", "1.200 euro": "1200",
                              "1.200 di 1.500": "1200"}.items():
            with self.subTest(pezzo=pezzo):
                self.assertEqual(servi.chiavi_corte({"ACC": [pezzo]}, ""), {"a": atteso})

    def test_solo_gli_importi_cambiano(self):
        # Busta e busta cliente restano numeri di sole cifre; conta solo il primo pezzo di ogni etichetta.
        campi = {"BUSTA": ["1.200"], "BCLI": ["12,5"], "PREV": ["18,50", "30"], "ACC": ["5,00", "7"]}
        self.assertEqual(servi.chiavi_corte(campi, ""), {"n": "busta cliente 12", "b": "1", "p": "18,50", "a": "5,00"})

    def test_numeri_assenti_niente_chiave(self):
        campi = {"BUSTA": ["busta"], "PREV": ["da fare"], "ACC": ["niente"]}
        self.assertEqual(servi.chiavi_corte(campi, ""), {})

    def test_vuoto(self):
        self.assertEqual(servi.chiavi_corte({}, "testo qualunque"), {})
        self.assertEqual(servi.contenuto({}, "testo"), "{}")

    def test_c_solo_da_cons(self):
        # Nessun CONS: niente «c», anche se il dettato ha una data o un giorno (la data di oggi non c'entra).
        testo = "collana da accorciare per lunedì 21/12"
        self.assertNotIn("c", servi.chiavi_corte({"DESCR": ["collana da accorciare"]}, testo))
        self.assertEqual(servi.chiavi_corte({"CONS": ["lunedì 21/12", "martedì"]}, testo)["c"], "lunedì 21/12")

    def test_contenuto_compatto_senza_escape(self):
        s = servi.contenuto({"DESCR": ["perché è così"]}, "perché è così")
        self.assertEqual(s, '{"d":"perché è così"}')


class Unisci(unittest.TestCase):
    """unisci() di traduttore_ner.py: la descrizione spezzata da BERT sui punti."""

    def test_punto_fra_pezzi(self):
        self.assertEqual(servi.unisci("anello rotto. Sostituire pietra", ["anello rotto", "Sostituire pietra"]),
                         "anello rotto. Sostituire pietra")

    def test_virgola_e_spazi(self):
        self.assertEqual(servi.unisci("orecchini , pulire", ["orecchini", "pulire"]), "orecchini , pulire")

    def test_parole_in_mezzo_uno_spazio(self):
        self.assertEqual(servi.unisci("collana poi la chiusura", ["collana", "chiusura"]), "collana chiusura")

    def test_pezzo_non_trovato(self):
        self.assertEqual(servi.unisci("abc", ["abc", "zzz"]), "abc zzz")

    def test_pezzi_attaccati_uno_spazio(self):
        self.assertEqual(servi.unisci("anellorotto", ["anello", "rotto"]), "anello rotto")

    def test_pezzi_ripetuti(self):
        self.assertEqual(servi.unisci("oro. oro", ["oro", "oro"]), "oro. oro")

    def test_un_pezzo(self):
        self.assertEqual(servi.unisci("solo questo", ["solo questo"]), "solo questo")


class Cap(unittest.TestCase):
    def test_cap(self):
        self.assertEqual(servi.cap("ugo de prova"), "Ugo De Prova")
        self.assertEqual(servi.cap("McProva ugo"), "McProva Ugo")
        self.assertEqual(servi.cap("  ugo   ada "), "Ugo Ada")


class Pezzi(unittest.TestCase):
    """La parte di ner.estrai dopo l'argmax: dagli offset e dalle etichette ai pezzi per tipo."""

    def test_unione_e_ripulitura(self):
        testo = "Ugo Inventato, anello rotto."
        off = [(0, 0), (0, 3), (4, 13), (13, 14), (15, 21), (22, 27), (27, 28), (0, 0)]
        lab = ["O", "B-NOME", "B-COGNOME", "O", "B-DESCR", "I-DESCR", "I-DESCR", "O"]
        self.assertEqual(servi.campi_da_etichette(testo, off, lab),
                         {"NOME": ["Ugo"], "COGNOME": ["Inventato"], "DESCR": ["anello rotto"]})

    def test_token_speciali_non_contano(self):
        # Offset vuoto (CLS, SEP) anche se BERT gli dà un'etichetta: non apre un pezzo vuoto.
        self.assertEqual(servi.campi_da_etichette("ugo", [(0, 0), (0, 3), (0, 0)], ["B-DESCR", "B-NOME", "I-NOTA"]),
                         {"NOME": ["ugo"]})

    def test_b_attaccato_continua(self):
        # Un B- dello stesso tipo senza spazio prima continua il pezzo (sottoparole).
        testo = "anellino"
        self.assertEqual(servi.campi_da_etichette(testo, [(0, 5), (5, 8)], ["B-DESCR", "B-DESCR"]),
                         {"DESCR": ["anellino"]})

    def test_b_dopo_solo_spazi_continua(self):
        # Come ner.estrai: fra i due pezzi solo spazi, il B- continua il pezzo.
        testo = "ugo ada"
        self.assertEqual(servi.campi_da_etichette(testo, [(0, 3), (4, 7)], ["B-NOME", "B-NOME"]),
                         {"NOME": ["ugo ada"]})

    def test_b_dopo_altro_testo_nuovo_pezzo(self):
        testo = "ugo e ada"
        self.assertEqual(servi.campi_da_etichette(testo, [(0, 3), (4, 5), (6, 9)], ["B-NOME", "O", "B-NOME"]),
                         {"NOME": ["ugo", "ada"]})


class Dettato(unittest.TestCase):
    """Il dettato dal messaggio dell'utente come lo scrive il Go."""

    def test_formato_del_go(self):
        self.assertEqual(servi.dettato_da(domanda("anello da pulire")), "anello da pulire")

    def test_piu_righe(self):
        self.assertEqual(servi.dettato_da(domanda("anello da pulire\nseconda riga\n")),
                         "anello da pulire\nseconda riga")

    def test_conta_la_prima_riga_dettato(self):
        self.assertEqual(servi.dettato_da(domanda("primo\nDettato: secondo")), "primo\nDettato: secondo")

    def test_dettato_vuoto(self):
        self.assertEqual(servi.dettato_da(domanda("")), "")

    def test_dettato_che_contiene_dettato(self):
        self.assertEqual(servi.dettato_da(domanda("scrivi Dettato: due volte")), "scrivi Dettato: due volte")

    def test_senza_dettato(self):
        for c in ["Oggi: giovedì 17/12/2026", "anello da pulire", "Oggi: giovedì 17/12/2026 Dettato: in riga", ""]:
            with self.assertRaises(servi.ErroreRichiesta, msg=c) as e:
                servi.dettato_da(c)
            self.assertEqual(e.exception.stato, 400)

    def test_ultimo_messaggio_utente(self):
        b = json.dumps({"messages": [{"role": "user", "content": domanda("primo")},
                                     {"role": "assistant", "content": "{}"},
                                     {"role": "user", "content": domanda("secondo")}]}).encode()
        self.assertEqual(servi.dettato_dal_corpo(b), "secondo")

    def test_sistema_ignorato(self):
        b = corpo(domanda("collana"), altri=[{"role": "system", "content": "Dettato: non questo"}])
        self.assertEqual(servi.dettato_dal_corpo(b), "collana")

    def test_corpi_sbagliati(self):
        for b in [b"non json", b"[]", b'{"messages": "x"}', b'{"messages": []}',
                  corpo(domanda("x"), ruolo="system"), corpo(["parti"]), b'{"messages": [3]}',
                  "\xff".encode("latin-1")]:
            with self.assertRaises(servi.ErroreRichiesta, msg=b) as e:
                servi.dettato_dal_corpo(b)
            self.assertEqual(e.exception.stato, 400)


class Lunghezza(unittest.TestCase):
    def test_lunghezza_da(self):
        self.assertEqual(servi.lunghezza_da("12"), 12)
        self.assertEqual(servi.lunghezza_da(" 0 "), 0)
        for v in ["²", "٣", "-5", "+3", "abc", "", " ", "1 2", "1.0", "0x10"]:
            with self.assertRaises(servi.ErroreRichiesta, msg=v) as e:
                servi.lunghezza_da(v)
            self.assertEqual(e.exception.stato, 400)
        with self.assertRaises(servi.ErroreRichiesta) as e:
            servi.lunghezza_da(None)
        self.assertEqual(e.exception.stato, 411)


class RispostaOpenAI(unittest.TestCase):
    def test_forma(self):
        r = servi.risposta_openai('{"d":"x"}', "bert-prova", 1766000000)
        self.assertEqual(r["object"], "chat.completion")
        self.assertEqual(r["model"], "bert-prova")
        self.assertEqual(r["created"], 1766000000)
        self.assertTrue(r["id"])
        self.assertEqual(r["choices"][0]["message"], {"role": "assistant", "content": '{"d":"x"}'})
        self.assertEqual(r["choices"][0]["finish_reason"], "stop")
        self.assertEqual(r["choices"][0]["index"], 0)
        self.assertIn("usage", r)


class Argomenti(unittest.TestCase):
    def test_obbligatori(self):
        for a in [[], ["--porta", "27304"], ["--modello", "x"], ["--modello", "x", "--porta", "0"],
                  ["--modello", "x", "--porta", "70000"], ["--modello", "x", "--porta", "1", "--host", "0.0.0.0"]]:
            with self.assertRaises(SystemExit, msg=a):
                servi.argomenti(a)

    def test_buoni(self):
        a = servi.argomenti(["--modello", "/x/finale", "--porta", "27304"])
        self.assertEqual((a.modello, a.porta), ("/x/finale", 27304))

    def test_nome_dalla_cartella(self):
        self.assertEqual(servi.nome_del_modello("/x/out-ner-bert-v5/finale"), "out-ner-bert-v5")
        self.assertEqual(servi.nome_del_modello("/x/out-ner-bert-v5/finale/"), "out-ner-bert-v5")
        self.assertEqual(servi.nome_del_modello("/x/mio-bert"), "mio-bert")


class ServerVero(unittest.TestCase):
    """Il server su una porta effimera di 127.0.0.1 con il modello finto."""

    def setUp(self):
        self.chiamate = []

        def finto(testo):
            self.chiamate.append(testo)
            if "anello" in testo:
                return {"NOME": ["ugo"], "COGNOME": ["inventato"], "DESCR": ["anello da pulire"], "CONS": ["sabato"]}
            return {}

        self.srv = servi.crea_server(0, finto, "bert-finto", attesa_socket=0.5, log=zitto)
        self.porta = self.srv.server_address[1]
        self.filo = threading.Thread(target=self.srv.serve_forever, daemon=True)
        self.filo.start()

    def tearDown(self):
        self.srv.shutdown()
        self.srv.server_close()
        self.filo.join(5)

    def chiedi(self, metodo, percorso, b=None, intestazioni=None):
        c = http.client.HTTPConnection("127.0.0.1", self.porta, timeout=5)
        try:
            c.request(metodo, percorso, body=b, headers=intestazioni or {"Content-Type": "application/json"})
            r = c.getresponse()
            return r.status, r.getheader("Content-Type"), r.read()
        finally:
            c.close()

    def test_solo_localhost(self):
        self.assertEqual(self.srv.server_address[0], "127.0.0.1")

    def test_estrazione(self):
        stato, tipo, b = self.chiedi("POST", "/v1/chat/completions", corpo(domanda("Ugo inventato, anello da pulire, sabato")))
        self.assertEqual(stato, 200)
        self.assertEqual(tipo, "application/json")
        r = json.loads(b)
        self.assertEqual(r["model"], "bert-finto")
        self.assertEqual(json.loads(r["choices"][0]["message"]["content"]),
                         {"n": "Ugo Inventato", "d": "anello da pulire", "c": "sabato"})
        # A BERT arriva solo il dettato, senza la riga «Oggi:» (come nel traduttore).
        self.assertEqual(self.chiamate, ["Ugo inventato, anello da pulire, sabato"])

    def test_niente_trovato(self):
        stato, _, b = self.chiedi("POST", "/v1/chat/completions", corpo(domanda("boh")))
        self.assertEqual(stato, 200)
        self.assertEqual(json.loads(b)["choices"][0]["message"]["content"], "{}")

    def test_dettato_vuoto_senza_modello(self):
        stato, _, b = self.chiedi("POST", "/v1/chat/completions", corpo(domanda("")))
        self.assertEqual(stato, 200)
        self.assertEqual(json.loads(b)["choices"][0]["message"]["content"], "{}")
        self.assertEqual(self.chiamate, [])

    def test_400_senza_dettato(self):
        stato, tipo, b = self.chiedi("POST", "/v1/chat/completions", corpo("anello da pulire"))
        self.assertEqual(stato, 400)
        self.assertEqual(tipo, "application/json")
        self.assertIn("error", json.loads(b))
        self.assertEqual(self.chiamate, [])

    def test_400_non_json(self):
        stato, _, b = self.chiedi("POST", "/v1/chat/completions", b"{rotto")
        self.assertEqual(stato, 400)
        self.assertIn("error", json.loads(b))

    def test_413(self):
        grande = corpo(domanda("a" * (servi.MASSIMO_CORPO + 1)))
        stato, _, b = self.chiedi("POST", "/v1/chat/completions", grande)
        self.assertEqual(stato, 413)
        self.assertIn("error", json.loads(b))
        self.assertEqual(self.chiamate, [])

    def test_411_senza_lunghezza(self):
        c = http.client.HTTPConnection("127.0.0.1", self.porta, timeout=5)
        try:
            c.putrequest("POST", "/v1/chat/completions")
            c.endheaders()
            r = c.getresponse()
            self.assertEqual(r.status, 411)
        finally:
            c.close()

    def grezza(self, richiesta, attesa=5):
        """Manda byte così come sono e legge tutta la risposta (il server chiude)."""
        k = socket.create_connection(("127.0.0.1", self.porta), timeout=attesa)
        try:
            k.sendall(richiesta)
            out = b""
            while True:
                b = k.recv(65536)
                if not b:
                    return out
                out += b
        finally:
            k.close()

    def test_content_length_sbagliato(self):
        # Cifre Unicode («²», «٣»), negativo, non numerico, vuoto: 400, mai un traceback senza risposta.
        for v in ["²".encode(), "٣".encode(), b"-5", b"abc", b"", b"1 2", b"+3"]:
            r = self.grezza(b"POST /v1/chat/completions HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nContent-Length: %s\r\n\r\n"
                            % (self.porta, v))
            self.assertTrue(r.startswith(b"HTTP/1.0 400 "), (v, r[:40]))
        self.assertEqual(self.chiamate, [])

    def test_corpo_al_bordo(self):
        # Il tetto è 1 MiB (revisione della 220: il Go accetta 5000 grafemi, che possono pesare molti byte).
        self.assertEqual(servi.MASSIMO_CORPO, 1 << 20)
        base = corpo(domanda("anello"))
        # Un corpo lungo esattamente MASSIMO_CORPO passa; un byte in più no.
        b = corpo(domanda("anello" + " " * (servi.MASSIMO_CORPO - len(base))))
        self.assertEqual(len(b), servi.MASSIMO_CORPO)
        stato, _, r = self.chiedi("POST", "/v1/chat/completions", b)
        self.assertEqual(stato, 200)
        self.assertEqual(self.chiamate, ["anello"])
        stato, _, _ = self.chiedi("POST", "/v1/chat/completions", b + b" ")
        self.assertEqual(stato, 413)
        self.assertGreaterEqual(servi.MASSIMO_CORPO, 1 << 20)  # il Go manda fino a 5000 grafemi

    def test_413_subito_se_enorme(self):
        # Oltre MASSIMO_DA_SCARTARE non si aspetta il corpo: 413 subito, non dopo l'attesa del socket.
        t0 = time.monotonic()
        r = self.grezza(b"POST /v1/chat/completions HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nContent-Length: %d\r\n\r\n{"
                        % (self.porta, servi.MASSIMO_DA_SCARTARE + 1))
        self.assertTrue(r.startswith(b"HTTP/1.0 413 "), r[:40])
        self.assertLess(time.monotonic() - t0, 0.4)

    def test_json_troppo_annidato(self):
        stato, _, b = self.chiedi("POST", "/v1/chat/completions", b"[" * 60000)
        self.assertEqual(stato, 400)
        self.assertIn("error", json.loads(b))

    def test_host(self):
        for h in ["127.0.0.1:%d" % self.porta, "localhost:%d" % self.porta]:
            stato, _, _ = self.chiedi("GET", "/health", intestazioni={"Host": h})
            self.assertEqual(stato, 200, h)
        for h in ["esempio.invalid:%d" % self.porta, "127.0.0.1", "127.0.0.1:%d" % (self.porta + 1), "localhost",
                  "127.0.0.1:%d.esempio.invalid" % self.porta, ""]:
            stato, _, _ = self.chiedi("GET", "/health", intestazioni={"Host": h})
            self.assertEqual(stato, 403, h)
            stato, _, _ = self.chiedi("POST", "/v1/chat/completions", corpo(domanda("anello")),
                                      intestazioni={"Host": h, "Content-Type": "application/json"})
            self.assertEqual(stato, 403, h)
        r = self.grezza(b"GET /health HTTP/1.0\r\n\r\n")  # senza Host
        self.assertTrue(r.startswith(b"HTTP/1.0 403 "), r[:40])
        self.assertEqual(self.chiamate, [])

    def test_404(self):
        for metodo, percorso in [("GET", "/"), ("GET", "/v1/chat/completions"), ("POST", "/health"), ("POST", "/v1/altro"),
                                 ("GET", "/health/x")]:
            stato, _, b = self.chiedi(metodo, percorso, b"{}" if metodo == "POST" else None)
            self.assertEqual(stato, 404, (metodo, percorso))
            self.assertIn("error", json.loads(b))

    def test_health(self):
        stato, tipo, b = self.chiedi("GET", "/health")
        self.assertEqual((stato, tipo, json.loads(b)), (200, "application/json", {"status": "ok"}))

    def test_client_lento_non_blocca(self):
        # Un client che apre e non manda niente: il server risponde ancora agli altri e chiude il lento.
        lento = socket.create_connection(("127.0.0.1", self.porta), timeout=5)
        try:
            lento.sendall(b"POST /v1/chat/completions HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nContent-Length: 100\r\n\r\n{" % self.porta)
            t0 = time.monotonic()
            stato, _, _ = self.chiedi("GET", "/health")
            self.assertEqual(stato, 200)
            self.assertLess(time.monotonic() - t0, 2)
            lento.settimeout(5)
            fine = lento.recv(4096)  # chiuso dal server dopo attesa_socket (vuoto o una risposta d'errore)
            self.assertLess(time.monotonic() - t0, 4)
            self.assertNotIn(b"200 OK", fine)
        finally:
            lento.close()

    def test_errore_del_modello_502(self):
        def rotto(testo):
            raise RuntimeError("guasto con " + testo)

        srv = servi.crea_server(0, rotto, "rotto", attesa_socket=0.5, log=zitto)
        f = threading.Thread(target=srv.serve_forever, daemon=True)
        f.start()
        try:
            c = http.client.HTTPConnection("127.0.0.1", srv.server_address[1], timeout=5)
            c.request("POST", "/v1/chat/completions", body=corpo(domanda("anello segreto")))
            r = c.getresponse()
            b = r.read()
            c.close()
            self.assertEqual(r.status, 502)
            self.assertNotIn(b"segreto", b)  # mai il dettato nella risposta d'errore
        finally:
            srv.shutdown()
            srv.server_close()
            f.join(5)


class ServerConAltriModelli(unittest.TestCase):
    def avvia(self, estrai):
        srv = servi.crea_server(0, estrai, "finto", attesa_socket=0.5, log=zitto)
        f = threading.Thread(target=srv.serve_forever, daemon=True)
        f.start()

        def ferma():
            srv.shutdown()
            srv.server_close()
            f.join(5)

        self.addCleanup(ferma)
        return srv.server_address[1]

    def test_un_dettato_alla_volta(self):
        dentro, massimo, giro = [0], [0], threading.Lock()

        def lento(testo):
            with giro:
                dentro[0] += 1
                massimo[0] = max(massimo[0], dentro[0])
            time.sleep(0.2)
            with giro:
                dentro[0] -= 1
            return {}

        porta = self.avvia(lento)
        stati = []

        def manda():
            c = http.client.HTTPConnection("127.0.0.1", porta, timeout=10)
            c.request("POST", "/v1/chat/completions", body=corpo(domanda("anello")))
            stati.append(c.getresponse().status)
            c.close()

        fili = [threading.Thread(target=manda) for _ in range(4)]
        for f in fili:
            f.start()
        for f in fili:
            f.join(10)
        self.assertEqual(stati, [200] * 4)
        self.assertEqual(massimo[0], 1)

    def test_errore_inatteso_500(self):
        # Un errore fuori dal modello (qui contenuto() che salta) dà 500 con il solo tipo, mai il dettato.
        porta = self.avvia(lambda t: {"DESCR": [t]})
        vecchio = servi.contenuto

        def rotto(campi, testo):
            raise KeyError("segretissimo " + testo)

        servi.contenuto = rotto
        try:
            c = http.client.HTTPConnection("127.0.0.1", porta, timeout=5)
            c.request("POST", "/v1/chat/completions", body=corpo(domanda("segretissimo")))
            r = c.getresponse()
            b = r.read()
            c.close()
        finally:
            servi.contenuto = vecchio
        self.assertIn(r.status, (500, 502))
        self.assertNotIn(b"segretissimo", b)
        self.assertIn(b"KeyError", b)

    def test_errore_fuori_dal_modello_500(self):
        porta = self.avvia(lambda t: {})
        vecchio = servi.dettato_dal_corpo

        def rotto(corpo):
            raise ValueError("segretissimo")

        servi.dettato_dal_corpo = rotto
        try:
            c = http.client.HTTPConnection("127.0.0.1", porta, timeout=5)
            c.request("POST", "/v1/chat/completions", body=corpo(domanda("x")))
            r = c.getresponse()
            b = r.read()
            c.close()
        finally:
            servi.dettato_dal_corpo = vecchio
        self.assertEqual(r.status, 500)
        self.assertNotIn(b"segretissimo", b)
        self.assertIn(b"ValueError", b)


class NienteDettatiNelLog(unittest.TestCase):
    def test_log(self):
        righe = []
        srv = servi.crea_server(0, lambda t: {"DESCR": [t]}, "finto", attesa_socket=0.5, log=righe.append)
        f = threading.Thread(target=srv.serve_forever, daemon=True)
        f.start()
        try:
            for percorso, b in [("/v1/chat/completions", corpo(domanda("parolasegretissima"))),
                                ("/v1/chat/completions", corpo("parolasegretissima senza riga")),
                                ("/v1/chat/completions?q=parolasegretissima", corpo(domanda("x"))),
                                ("/parolasegretissima", b"{}")]:
                c = http.client.HTTPConnection("127.0.0.1", srv.server_address[1], timeout=5)
                c.request("POST", percorso, body=b)
                c.getresponse().read()
                c.close()
        finally:
            srv.shutdown()
            srv.server_close()
            f.join(5)
        self.assertEqual(len(righe), 4)
        tutto = "\n".join(righe)
        self.assertNotIn("parolasegretissima", tutto)
        self.assertIn("POST /v1/chat/completions 200", tutto)
        self.assertIn("POST /v1/chat/completions 400", tutto)
        self.assertIn("POST (altro) 404", tutto)

    def test_log_predefinito_su_stderr(self):
        vecchio, uscita = sys.stderr, io.StringIO()
        sys.stderr = uscita
        try:
            servi.log_su_stderr("riga")
        finally:
            sys.stderr = vecchio
        self.assertEqual(uscita.getvalue(), "riga\n")


class Etichette(unittest.TestCase):
    def test_etichette(self):
        servi.controlla_etichette({i: e for i, e in enumerate(servi.ETICHETTE)})
        servi.controlla_etichette({str(i): e for i, e in enumerate(servi.ETICHETTE)})
        self.assertEqual(len(servi.ETICHETTE), 21)
        for sbagliate in [{}, {0: "O"}, {i: f"LABEL_{i}" for i in range(21)},
                          {i: e for i, e in enumerate(list(reversed(servi.ETICHETTE)))}]:
            with self.assertRaises(SystemExit):
                servi.controlla_etichette(sbagliate)


class _Lista(list):
    def tolist(self):
        return list(self)


class CaricaModelloFinto(unittest.TestCase):
    """carica_modello con torch e transformers finti in sys.modules: thread, sola lettura, CPU, etichette, 128 token."""

    def setUp(self):
        self.visto = {}
        visto = self.visto

        class NoGrad:
            def __enter__(self):
                visto["no_grad"] = True

            def __exit__(self, *a):
                return False

        torch = types.ModuleType("torch")
        torch.set_num_threads = lambda n: visto.__setitem__("fili", n)
        torch.no_grad = NoGrad

        class Logit:
            def argmax(self, asse):
                visto["asse"] = asse
                return _Lista([0, servi.ETICHETTE.index("B-NOME"), 0])

        class Uscita:
            logits = [Logit()]

        self.id2label = {i: e for i, e in enumerate(servi.ETICHETTE)}

        class Modello:
            config = types.SimpleNamespace(id2label=self.id2label)

            def to(self, dove):
                visto["dove"] = dove
                return self

            def eval(self):
                visto["eval"] = True
                return self

            def __call__(self, **enc):
                visto["enc"] = sorted(enc)
                return Uscita()

        def tokenizer(testo, **kw):
            visto["tok"] = kw
            return {"input_ids": "x", "offset_mapping": [_Lista([(0, 0), (0, 3), (0, 0)])]}

        tr = types.ModuleType("transformers")
        tr.AutoTokenizer = types.SimpleNamespace(
            from_pretrained=lambda c, **kw: visto.__setitem__("tok_da", (c, kw)) or tokenizer)
        tr.AutoModelForTokenClassification = types.SimpleNamespace(
            from_pretrained=lambda c, **kw: visto.__setitem__("mod_da", (c, kw)) or Modello())
        self.vecchi = {k: sys.modules.get(k) for k in ("torch", "transformers")}
        sys.modules["torch"], sys.modules["transformers"] = torch, tr
        self.ambiente = dict(os.environ)

    def tearDown(self):
        for k, v in self.vecchi.items():
            if v is None:
                sys.modules.pop(k, None)
            else:
                sys.modules[k] = v
        os.environ.clear()
        os.environ.update(self.ambiente)

    def test_carica_ed_estrae(self):
        estrai = servi.carica_modello("/cartella/finale")
        self.assertEqual(estrai("ugo"), {"NOME": ["ugo"]})
        v = self.visto
        self.assertEqual(v["fili"], 4)
        self.assertEqual(v["tok_da"], ("/cartella/finale", {"local_files_only": True}))
        self.assertEqual(v["mod_da"], ("/cartella/finale", {"local_files_only": True}))
        self.assertEqual((v["dove"], v["eval"], v["no_grad"], v["asse"]), ("cpu", True, True, -1))
        self.assertEqual(v["tok"], {"return_offsets_mapping": True, "return_tensors": "pt", "truncation": True,
                                    "max_length": 128})
        self.assertEqual(v["enc"], ["input_ids"])  # offset_mapping non va al modello
        self.assertEqual(os.environ.get("CUDA_VISIBLE_DEVICES"), "")
        self.assertEqual(os.environ.get("HF_HUB_OFFLINE"), "1")

    def test_etichette_sbagliate(self):
        self.id2label.clear()
        self.id2label.update({i: f"LABEL_{i}" for i in range(21)})
        with self.assertRaises(SystemExit):
            servi.carica_modello("/cartella/finale")


class NienteTorchAllImport(unittest.TestCase):
    def test_import_leggero(self):
        # servi si importa senza torch né transformers: li carica solo carica_modello.
        self.assertNotIn("torch", servi.__dict__)
        self.assertNotIn("transformers", servi.__dict__)


if __name__ == "__main__":
    unittest.main()
