//go:build linux

package main

import (
	"errors"
	"fmt"
	"net"
	"syscall"
)

// indirizzoDiProva è di TEST-NET-1 (RFC 5737), solo per la documentazione: non è di nessuno. La porta è «discard».
const indirizzoDiProva = "192.0.2.1:9"

// senzaUscita è riuscita solo se il filtro di IPAddressDeny= ha rifiutato un pacchetto verso fuori. systemd, su una macchina
// senza BPF per i cgroup, salta il divieto con un avviso e avvia lo stesso: per questo gestrip-demo.service passa prima di qui.
//
// Un datagramma UDP, non una connessione TCP: il filtro scarta il pacchetto in uscita e il kernel dà EPERM a chi ha chiamato
// sendto, mentre tcp_connect ignora quell'errore e ritrasmette, quindi un TCP rifiutato e uno senza risposta scadono uguale.
// Il filtro è uno solo per i due protocolli.
func senzaUscita(indirizzo string) error {
	c, err := net.Dial("udp", indirizzo) // non manda niente: sceglie la rotta, e il filtro non lo vede
	if err != nil {
		return esitoRete(err, nil)
	}
	_, err = c.Write([]byte{0})
	_ = c.Close()
	return esitoRete(nil, err)
}

func esitoRete(apertura, scrittura error) error {
	switch {
	case apertura == nil && scrittura == nil:
		return errors.New("il divieto di uscita non funziona su questa macchina: un pacchetto è partito. La demo non si accende")
	case errors.Is(scrittura, syscall.EPERM):
		return nil
	}
	return fmt.Errorf("non so se il divieto di uscita funziona, la demo non si accende: voluto «operation not permitted» in scrittura, avuto: %w",
		errors.Join(apertura, scrittura))
}
