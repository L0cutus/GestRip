package scambio

import (
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// Il segno dell'ultimo tentativo di ripresa (slice 269, D-266): lo scrive l'aiutante prima di guardare il disco, lo legge
// anche serve per non chiedere due volte nella stessa accensione del PC.

const fileAccensione = "/proc/sys/kernel/random/boot_id"

// Accensione è l'identificativo dell'accensione del PC: cambia a ogni avvio del sistema.
func Accensione() (string, error) {
	b, err := os.ReadFile(fileAccensione)
	if err != nil {
		return "", fmt.Errorf("scambio: accensione del PC: %w", err)
	}
	s := strings.TrimSpace(string(b))
	if s == "" {
		return "", errors.New("scambio: accensione del PC vuota")
	}
	return s, nil
}

type tentativo struct {
	Id         string `json:"id"`
	Accensione string `json:"accensione"`
}

// GiàTentata dice se in questa accensione l'aiutante ha già provato a riprendere l'operazione id. Un segno che manca o che
// non si capisce vale no: il tentativo in più non tocca niente.
func GiàTentata(file, id, accensione string) (bool, error) {
	fi, err := os.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !fi.Mode().IsRegular()) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("scambio: tentativo di ripresa: %w", err)
	}
	f, err := os.Open(file)
	if err != nil {
		return false, fmt.Errorf("scambio: tentativo di ripresa: %w", err)
	}
	b, err := io.ReadAll(io.LimitReader(f, 4<<10))
	_ = f.Close() // solo lettura
	if err != nil {
		return false, fmt.Errorf("scambio: tentativo di ripresa: %w", err)
	}
	var t tentativo
	if jsonv2.Unmarshal(b, &t) != nil {
		return false, nil
	}
	return aggiorna.IdValido(id) && t.Id == id && t.Accensione == accensione, nil
}

// fsyncDellaCartella rende durevole una rinomina (un aggancio per i test).
var fsyncDellaCartella = func(p string) error {
	d, err := os.Open(p)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

// segnoAperta è NomeAperta.
type segnoAperta struct {
	Id string `json:"id"`
}

// SegnaAperta scrive, durevole, che la versione nuova dell'aggiornamento id sta per aprirsi al negozio. Se non riesce non deve aprirsi.
func SegnaAperta(cartellaDati, id string) error {
	if !aggiorna.IdValido(id) {
		return fmt.Errorf("%s: id non valido", NomeAperta)
	}
	return scriviDurevole(cartellaDati, NomeAperta, segnoAperta{Id: id}, 0o600)
}

// scriviDurevole scrive v in cartella/nome: temporaneo nella stessa cartella, fsync, rinomina, fsync della cartella.
func scriviDurevole(cartella, nome string, v any, permessi os.FileMode) error {
	b, err := jsonv2.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(cartella, "."+nome+"-*.tmp")
	if err != nil {
		return fmt.Errorf("%s: %w", nome, err)
	}
	defer func() { _ = os.Remove(f.Name()) }() // dopo la rinomina non c'è più
	_, err = f.Write(append(b, '\n'))
	err = errors.Join(err, f.Chmod(permessi), f.Sync(), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), filepath.Join(cartella, nome))
	}
	if err == nil {
		err = fsyncDellaCartella(cartella)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", nome, err)
	}
	return nil
}

// segnoProva è NomeProva: quando è cominciata l'ultima prova della versione nuova, in quale accensione del PC, e se dopo si può
// ancora tornare indietro. Un ritorno vietato una volta resta vietato. Il permesso è scritto in positivo: un campo che manca lo nega.
type segnoProva struct {
	Id              string    `json:"id"`
	Da              string    `json:"da"` // la versione della copia: nel giornale la può scrivere l'utente del servizio
	A               string    `json:"a"`
	Accensione      string    `json:"accensione"`
	Quando          time.Time `json:"quando"`
	Riprese         int       `json:"riprese"`
	RitornoPermesso bool      `json:"ritorno_permesso"`
	// Copia è la copia di prima come l'ha controllata il giro normale appena fatta.
	Copia segnoCopia `json:"copia"`
}

// segnoCopia riconosce la copia di prima dopo un riavvio. Il dispositivo no: il suo numero può cambiare da un'accensione all'altra.
type segnoCopia struct {
	Inode   uint64    `json:"inode"`
	Byte    int64     `json:"byte"`
	Scritta time.Time `json:"scritta"`
}
