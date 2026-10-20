package main

import (
	"os"
	"os/exec"
)

// relancer démarre la nouvelle version dans une nouvelle fenêtre, avec les
// mêmes options, sans rouvrir le navigateur.
func relancer(exe string) {
	// Le premier argument entre guillemets de « start » est le titre de la fenêtre.
	args := append([]string{"/c", "start", "", exe}, argumentsRelance()...)
	cmd := exec.Command("cmd", args...)
	cmd.Dir = dossierDe(exe)
	_ = cmd.Start()
	_ = os.Stdout.Sync()
}
