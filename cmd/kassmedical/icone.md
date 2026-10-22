# Icône du programme Windows

`rsrc_windows_amd64.syso` met `icone.ico` dans `kassmedical.exe` (Go
l'ajoute tout seul à la construction pour Windows). Après un changement
d'icône, le refaire avec :

    go run github.com/akavel/rsrc@v0.10.2 -ico icone.ico -arch amd64 -o rsrc_windows_amd64.syso

Le dessin d'origine est `web/public/favicon.svg`.
