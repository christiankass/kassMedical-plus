// Package web contient les écrans Svelte compilés, intégrés au binaire.
// Ils sont produits par `npm run build` dans le dossier web/ du dépôt.
package web

import (
	"embed"
	"io/fs"
	"mime"
)

// Windows ne connaît pas toujours ce type : sans lui, le navigateur ne
// propose pas d'installer kassMedical+ comme une application.
func init() { mime.AddExtensionType(".webmanifest", "application/manifest+json") }

//go:embed all:dist
var dist embed.FS

// Fichiers renvoie les fichiers de l'interface (index.html à la racine).
// ok vaut false si l'interface n'a pas été compilée.
func Fichiers() (fichiers fs.FS, ok bool) {
	sub, err := fs.Sub(dist, "dist/app")
	if err != nil {
		return nil, false
	}
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return nil, false
	}
	return sub, true
}
