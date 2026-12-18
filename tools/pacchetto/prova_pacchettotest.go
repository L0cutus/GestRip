//go:build pacchettotest

package main

// Solo il binario di prova, compilato con -tags pacchettotest dal test del programma vero (programma_linux_test.go),
// passa da qui: il controllo «rimovibile» è spento perché i test non toccano chiavette vere. Il binario normale non
// contiene questo file e non ha nessuna opzione o variabile d'ambiente che spenga il controllo.
func init() {
	controllaRimovibile = func(string) error { return nil }
	avvisoProva = "pacchetto: BINARIO DI PROVA (tag pacchettotest): controllo del dispositivo rimovibile spento, non usarlo per la chiave vera"
}
