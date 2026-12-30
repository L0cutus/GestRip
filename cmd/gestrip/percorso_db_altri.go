//go:build !linux

package main

import "os"

// cartellaCorrente fuori da Linux è quella di sempre: l'apparecchio è Linux.
func cartellaCorrente() (string, error) { return os.Getwd() }
