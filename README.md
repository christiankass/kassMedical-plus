# kassMedical+

Logiciel de gestion pour cliniques et centres de santé indépendants d'Afrique francophone (RD Congo, Congo-Brazzaville, Côte d'Ivoire, Cameroun, Sénégal, Togo).

L'application tourne en local dans chaque clinique, fonctionne sans internet, et se synchronise automatiquement en ligne quand la connexion revient.

Le périmètre du produit est décrit dans le [PRD](docs/PRD.md).

## Lancer kassMedical+ sous Windows

1. Récupérez `kassmedical.exe` (onglet **Actions** du dépôt GitHub, artefact `kassmedical-windows` de la dernière exécution réussie).
2. Placez-le dans un dossier, par exemple `C:\kassMedical`, puis double-cliquez dessus.
3. Une fenêtre noire s'ouvre (c'est le serveur : laissez-la ouverte), puis le navigateur affiche `http://localhost:8080`.

Les données sont rangées dans le dossier `donnees` à côté de l'exécutable : `plateforme.db` pour les comptes administrateurs kassMedical+, et un fichier `.db` par clinique dans `donnees\cliniques`.

### Premier lancement

1. La fenêtre noire affiche un **code d'installation** (par exemple `574-531`).
2. Le navigateur demande ce code, puis crée le **compte administrateur kassMedical+**.
3. Dans l'espace administrateur, **Nouvelle clinique** crée l'espace d'une clinique : nom, code, pays (la monnaie suit), logo et premier compte directeur.
4. Le directeur se connecte avec le code de la clinique, puis ouvre **Paramètres de la clinique** : coordonnées, logo, services, salles, types de consultation et leurs prix, organismes conventionnés et comptes du personnel.

L'espace administrateur est à l'adresse `http://localhost:8080/#/admin`. Il ne montre jamais les données des patients.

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
| `internal/base` | Ouverture des fichiers SQLite et évolution de leur schéma (migrations) |
| `internal/clinique` | Un fichier SQLite par clinique |
| `internal/plateforme` | Base de kassMedical+ : comptes administrateurs, code d'installation |
| `internal/parametres` | Paramétrage d'une clinique : coordonnées, logo, services, salles, tarifs, organismes |
| `internal/accueil` | Rendez-vous (agenda, conflits de créneaux) et file d'attente du jour (arrivée, orientation, appel, sortie) |
| `internal/patients` | Dossier patient : identité, recherche, doublons, prise en charge, antécédents, allergies, constantes, documents |
| `internal/pays` | Pays cibles et leurs monnaies |
| `internal/auth` | Comptes, mots de passe, sessions, blocage après échecs |
| `internal/roles` | Rôles et droits d'accès de chacun aux modules |
| `internal/audit` | Journal d'audit (ajout seul, la base refuse modification et effacement) |
| `internal/serveur` | API HTTP et service des écrans |
| `internal/demo` | Clinique de démonstration utilisée par les tests |
| `internal/web` | Écrans compilés intégrés à l'exécutable |
| `web` | Code source des écrans (Svelte), design décrit dans [docs/DESIGN.md](docs/DESIGN.md) |
