package main

// Il passo del logo (slice 170, scelta tecnica 3 del piano T4.15): la cattura sintetica non ha un logo, quindi
// senza questo passo le due app servirebbero sempre i ripieghi e la lettura del logo e delle icone non si
// confronterebbe mai su dati veri. Nello standalone ancora fermo, dopo gli altri passi e prima della copia, un
// PNG inventato (forme e colori generati dal banco, mai un logo vero, montato in sola lettura) passa da
// Branding.replace/3, la funzione del caricamento del titolare (go-baseline), con le scelte predefinite: lo
// standalone disegna con Pillow il logo JPEG e le due icone PNG e salva le tre righe di branding_assets, le
// impostazioni logo_* e la riga branding.updated. L'import porta tutto nel Go con gli stessi byte, quindi la
// lettura si confronta byte per byte.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"slices"
	"strings"
)

// Il logo inventato: largo e basso, così il logo (che tiene le dimensioni della sorgente) si distingue dalle icone.
const (
	latoLogoX = 320
	latoLogoY = 200
)

const logoStandalone = `GestripStandalone.LegacyImport.Release.quiet!()
{:ok, _} = Application.ensure_all_started(:gestrip_standalone)
import Ecto.Query, only: [from: 2]
alias GestripStandalone.{Repo, Branding}
alias GestripStandalone.LegacyImport.BrandingAsset
email = "/run/secrets/admin_email" |> File.read!() |> String.trim_trailing()
risultato =
  case Branding.replace("/catena/logo.png", %{}, %{actor: email}) do
    {:ok, scelte} ->
      immagini = Repo.all(from(a in BrandingAsset, order_by: a.kind, select: %{tipo: a.kind, mime: a.mime_type, byte: a.byte_size}))
      %{esito: "ok", modalita: scelte.modalita, immagini: immagini}
    errore -> %{esito: "errore", motivo: inspect(errore)}
  end
IO.puts("GR_LOGO:" <> Jason.encode!(risultato))
if risultato.esito != "ok", do: System.halt(1)`

// comandoLogo gira come le foto delle buste: stessa immagine, senza rete, stesse protezioni e stessi dati
// dell'istanza, più il PNG inventato in sola lettura.
func comandoLogo(n nomi, img string, env []string, p percorsiCatena) []string {
	a := append(passoSenzaRete(n, passoLogo), protezioniStandalone(n)...)
	a = append(a, montaggiStandalone(n)...)
	a = append(a, monta(p.logo, "/catena/logo.png", true)...)
	a = append(a, env...)
	return append(a, img, "bin/gestrip_standalone", "eval", logoStandalone)
}

// immagineLogo è una riga di branding_assets come la dice il passo.
type immagineLogo struct {
	Tipo string `json:"tipo"`
	Mime string `json:"mime"`
	Byte int64  `json:"byte"`
}

// esitoLogo è la riga GR_LOGO: del passo del logo.
type esitoLogo struct {
	Esito    string         `json:"esito"`
	Motivo   string         `json:"motivo"`
	Modalita string         `json:"modalita"`
	Immagini []immagineLogo `json:"immagini"`
}

// leggiEsitoLogo vuole una sola riga GR_LOGO: riuscita, senza campi in più, con la modalità predefinita e le tre
// righe (icon_192, icon_512, logo nell'ordine dei tipi) con i tipi di Branding.decode/1 e una dimensione.
func leggiEsitoLogo(out string) (esitoLogo, error) {
	righe := righeMarcatore(out, "GR_LOGO:")
	if len(righe) != 1 {
		return esitoLogo{}, fmt.Errorf("logo nello standalone: %d righe GR_LOGO, ne serve una", len(righe))
	}
	var e esitoLogo
	dec := json.NewDecoder(strings.NewReader(righe[0]))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&e); err != nil {
		return esitoLogo{}, fmt.Errorf("logo nello standalone: riga GR_LOGO non valida: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return esitoLogo{}, errors.New("logo nello standalone: dati dopo la riga GR_LOGO")
	}
	if e.Esito != "ok" {
		return esitoLogo{}, fmt.Errorf("logo nello standalone: esito %q: %s", e.Esito, e.Motivo)
	}
	if e.Modalita != "centrato_sfondo" {
		return esitoLogo{}, fmt.Errorf("logo nello standalone: modalità %q, attesa centrato_sfondo", e.Modalita)
	}
	tipi := func(i immagineLogo) string { return i.Tipo + " " + i.Mime }
	attese := []string{"icon_192 image/png", "icon_512 image/png", "logo image/jpeg"}
	var viste []string
	for _, i := range e.Immagini {
		viste = append(viste, tipi(i))
		if i.Byte < 1 {
			return esitoLogo{}, fmt.Errorf("logo nello standalone: %s di %d byte", i.Tipo, i.Byte)
		}
	}
	if !slices.Equal(viste, attese) {
		return esitoLogo{}, fmt.Errorf("logo nello standalone: immagini %q, attese %q", viste, attese)
	}
	return e, nil
}

// logoSintetico è un PNG inventato di latoLogoX×latoLogoY, generato a ogni giro (nessun file binario nel repo):
// uno sfondo trasparente, un tondo color oro e una barra blu. Il canale alfa prova anche lo sfondo bianco del
// logo piatto.
func logoSintetico() ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, latoLogoX, latoLogoY))
	for y := range latoLogoY {
		for x := range latoLogoX {
			dx, dy := x-110, y-100
			switch {
			case dx*dx+dy*dy <= 80*80:
				img.Set(x, y, color.NRGBA{R: 184, G: 150, B: 12, A: 255})
			case x >= 200 && x < 300 && y >= 70 && y < 130:
				img.Set(x, y, color.NRGBA{R: 30, G: 60, B: 160, A: 255})
			}
		}
	}
	var b bytes.Buffer
	err := png.Encode(&b, img)
	return b.Bytes(), err
}

// logoNelloStandalone fa il passo del logo e ne dà l'esito controllato.
func logoNelloStandalone(n nomi, img string, env []string, p percorsiCatena) (esitoLogo, error) {
	logo, err := logoSintetico()
	if err != nil {
		return esitoLogo{}, fmt.Errorf("logo sintetico: %w", err)
	}
	if err := scriviPrivato(p.logo, string(logo)); err != nil {
		return esitoLogo{}, err
	}
	fmt.Println("catena: logo caricato nello standalone…")
	out, errDocker := dockerTiene(comandoLogo(n, img, env, p)...)
	e, err := leggiEsitoLogo(out)
	if err != nil {
		return esitoLogo{}, errors.Join(err, errDocker)
	}
	if errDocker != nil {
		return esitoLogo{}, fmt.Errorf("logo nello standalone: %w", errDocker)
	}
	return e, nil
}
