# kassMedical+

Logiciel de gestion pour cliniques et centres de santé indépendants d'Afrique francophone (RD Congo, Congo-Brazzaville, Côte d'Ivoire, Cameroun, Sénégal, Togo).

L'application tourne en local dans chaque clinique, fonctionne sans internet, et se synchronise automatiquement en ligne quand la connexion revient.

Le périmètre du produit est décrit dans le [PRD](docs/PRD.md).

## Lancer kassMedical+ sous Windows

1. Récupérez `kassmedical.exe` (onglet **Actions** du dépôt GitHub, artefact `kassmedical-windows` de la dernière exécution réussie).
2. Placez-le dans un dossier, par exemple `C:\kassMedical`, puis double-cliquez dessus.
3. Une fenêtre noire s'ouvre (c'est le serveur : laissez-la ouverte), puis le navigateur affiche `http://localhost:8080`.

Les données sont rangées dans le dossier `donnees` à côté de l'exécutable : un fichier `.db` par clinique.

Au premier lancement, une **clinique de démonstration** est créée avec un compte par rôle (`directeur`, `medecin`, `infirmier`, `accueil`, `laborantin`, `pharmacien`, `caissier`), tous avec le mot de passe `demo2026`. Elle sera remplacée par la vraie création de clinique à l'étape 2.

Options : `kassmedical.exe -port 9000 -donnees D:\kassMedical\donnees -navigateur=false`.

## Pour les développeurs

Il faut [Go](https://go.dev) et [Node.js](https://nodejs.org).

```sh
cd web && npm install && npm run build && cd ..   # écrans Svelte → internal/web/dist/app
go test ./...                                      # tests
go run ./cmd/kassmedical                           # serveur sur http://localhost:8080
GOOS=windows GOARCH=amd64 go build -o kassmedical.exe ./cmd/kassmedical
```

Pendant le travail sur les écrans, `npm run dev` (dans `web/`) recharge la page à chaque modification et envoie les appels `/api` au serveur Go.

### Organisation du code

| Dossier | Rôle |
|---|---|
| `cmd/kassmedical` | Point d'entrée : l'exécutable unique |
| `internal/clinique` | Un fichier SQLite par clinique, et l'évolution de son schéma |
| `internal/auth` | Comptes, mots de passe, sessions, blocage après échecs |
| `internal/roles` | Rôles et droits d'accès de chacun aux modules |
| `internal/audit` | Journal d'audit (ajout seul, la base refuse modification et effacement) |
| `internal/serveur` | API HTTP et service des écrans |
| `internal/web` | Écrans compilés intégrés à l'exécutable |
| `web` | Code source des écrans (Svelte) |
