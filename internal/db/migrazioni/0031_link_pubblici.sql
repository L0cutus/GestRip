-- I link pubblici (slice 198, D-189 e D-190, Stefano 14/12/2026). Solo Go: lo standalone non ha niente di questo
-- (importer.ColonneSoloGo e TriggerSoloGo).
--
-- Il link del lotto d'avviso (/lotto/<codice>, D-189). Il lotto tiene solo l'impronta del codice: la colonna token
-- diventa hash_token, con l'SHA-256 del codice in esadecimale minuscolo (64 caratteri; la funzione Go
-- gestrip_sha256_esadecimale, db.ImprontaEsadecimale). Resta TEXT NOT NULL UNIQUE: una colonna UNIQUE non si toglie
-- e la tabella non si ricostruisce (buste la nomina con ON DELETE RESTRICT). Il codice in chiaro c'è solo
-- nel momento dell'invio e del reinvio, nel messaggio all'oreficeria. Un link che vale già, importato o mandato prima,
-- continua a valere: la sua impronta è quella del codice che l'oreficeria ha.
--   - link_inviato_il: quando è stato mandato il codice di adesso, cioè l'ultimo invio o reinvio; NULL vuol dire il
--     primo invio (inviato_il), come per i lotti importati e per quelli di prima di questa migrazione. Il link vale 90
--     giorni da lì.
--   - link_spento_il: «Spegni il link» del titolare. Un lotto spento non si reinvia. accesso_pubblico_spento_il
--     resta quello dello standalone (il link storico non riattivato all'import).
-- Il link vale solo per un lotto inviato, non chiuso, non spento (né dall'import né dal titolare) e mandato da meno
-- di 90 giorni: lo decide la query della pagina pubblica (buste.lottoPubblico), non una colonna.
ALTER TABLE lotti_avviso RENAME COLUMN token TO hash_token;
UPDATE lotti_avviso SET hash_token = gestrip_sha256_esadecimale(hash_token);
ALTER TABLE lotti_avviso ADD COLUMN link_inviato_il TEXT CHECK (link_inviato_il IS NULL OR link_inviato_il GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]T[0-2][0-9]:[0-5][0-9]:[0-6][0-9].[0-9][0-9][0-9][0-9][0-9][0-9]Z');
ALTER TABLE lotti_avviso ADD COLUMN link_spento_il TEXT CHECK (link_spento_il IS NULL OR link_spento_il GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]T[0-2][0-9]:[0-5][0-9]:[0-6][0-9].[0-9][0-9][0-9][0-9][0-9][0-9]Z');

-- Il link dell'artigiano (/artigiano/<id>?t=, D-190). versione_link_artigiano entra nella firma dei gettoni del Go
-- («g2.<versione>.…»); alzarla spegne tutti i link mandati prima. I gettoni con la versione 0 sono anche quelli già
-- in giro: i «g1.» del Go fino alla 197, i Phoenix.Token dello standalone (D-87) e i vecchi link del Flask, che
-- valgono solo finché la versione è 0. L'import scrive 0.
ALTER TABLE buste ADD COLUMN versione_link_artigiano INTEGER NOT NULL DEFAULT 0 CHECK (versione_link_artigiano >= 0);

-- La versione si alza da sola quando la busta passa da un artigiano a un altro (o a nessuno) e quando rientra
-- dall'artigiano; non quando riceve il primo artigiano (prima non c'era nessun link da spegnere): lo tiene il database, così conta chiunque scriva (la scheda, la consegna, il rientro, il rientro dal
-- QR), come versioni_stato_buste_conta. «Revoca il link» del titolare la alza dal codice, con la sua riga d'audit.
-- L'import scrive con INSERT, che il trigger non vede. Una migrazione che ricostruisce la tabella buste deve rifarlo.
CREATE TRIGGER buste_link_artigiano_spento
AFTER UPDATE OF artigiano_id, rientrata_artigiano_il ON buste
WHEN (OLD.artigiano_id IS NOT NULL AND NEW.artigiano_id IS NOT OLD.artigiano_id)
  OR (NEW.rientrata_artigiano_il IS NOT NULL AND NEW.rientrata_artigiano_il IS NOT OLD.rientrata_artigiano_il)
BEGIN
  UPDATE buste SET versione_link_artigiano = versione_link_artigiano + 1 WHERE id = NEW.id;
END;

-- Il link del cliente revocato dal titolare (D-191). token_pubblico_revocato_il lo scrivono sia «Revoca link» del
-- titolare sia la revoca per il cambio di controparte (e l'import, per le revoche dello standalone): solo la prima
-- deve fermare la rinascita del link al prossimo avviso. token_pubblico_revocato_dal_titolare è 1 solo dopo «Revoca
-- link»; «Genera nuovo link» e la rinascita lo riportano a 0. Le revoche già scritte e quelle importate restano 0 e
-- rinascono come prima.
ALTER TABLE buste ADD COLUMN token_pubblico_revocato_dal_titolare INTEGER NOT NULL DEFAULT 0 CHECK (token_pubblico_revocato_dal_titolare IN (0, 1));

-- I testi degli invii registrati (la lista «📨 Invii registrati» della scheda, che vede anche il dipendente) non
-- tengono il codice del lotto in chiaro: «…/lotto/<codice>» diventa «…/lotto/…» (MascheraLinkLotto). Da qui lo
-- maschera il codice quando registra l'invio; il codice in chiaro resta solo nel link wa.me della risposta.
UPDATE messaggi_in_uscita SET testo = gestrip_maschera_link_lotto(testo) WHERE testo LIKE '%/lotto/%';
