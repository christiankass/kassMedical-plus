# Design System — kassMedical+

Aperçu visuel : [design-preview.html](design-preview.html) (spécimen, écrans ; ses couleurs datent d'avant la palette bleue du 22/10/2026).

## Product Context
- **Quoi** : logiciel de gestion de clinique (SIH / dossier patient informatisé) vendu par abonnement, installé sur un serveur local dans chaque clinique, avec synchronisation vers le cloud.
- **Pour qui** : personnel des cliniques (accueil, infirmiers, médecins, laborantins, pharmaciens, caissiers, directeurs) et, via l'application mobile, les patients.
- **Espace** : SIH pour cliniques privées d'Afrique francophone (RDC, Congo-Brazzaville, Côte d'Ivoire, Cameroun, Sénégal, Togo).
- **Type** : web app / tableau de bord + application mobile (patient et médecin).
- **Memorable thing** : sérieux et rassurant, lisible sur un vieil écran de cabinet comme sur un téléphone.

## Aesthetic Direction
- **Direction** : Industrial/Utilitarian adouci (fonction d'abord, données denses, touche humaine sur les titres).
- **Décoration** : minimal. La typographie et les couleurs d'état font le travail.
- **Mood** : clair, calme, propre. Rien ne doit inquiéter sauf ce qui demande vraiment l'attention (urgence, allergie).
- **Validé** : version claire (v2), le 20/10/2026. La v1 a été jugée trop sombre.

## Typography
- **Display/Hero** : Ubuntu (500) — titres de page.
- **Body** : Ubuntu (400/500/700) — choix de christian, accents français complets.
- **Data/Tables** : Ubuntu Mono (400/700) avec `tabular-nums` — n° de dossier, constantes, codes CIM-10, heures, montants (FC, FCFA).
- **Code** : Ubuntu Mono.
- **Loading** : polices **auto-hébergées** dans le build Svelte (les cliniques travaillent sans internet). Paquets @fontsource/ubuntu et @fontsource/ubuntu-mono (licence Ubuntu Font). Repli : Segoe UI / Consolas.
- **Scale** : 12 / 14 / 16 / 20 / 24 / 32 / 44 px. Texte courant 16 px minimum.

## Color
- **Approche** : balanced (deux bleus + un accent turquoise + des couleurs d'état réservées).
- **Palette (choisie par christian le 22/10/2026)** : bleu, bleu médical, turquoise et gris.
- **Bleu** : `#17549A` — marque, bouton principal, page active du menu, liens. Foncé (survol) `#11427A`, pâle `#E6EEF8`.
- **Bleu médical** : `#2D8BD0` — case active (contour), focus clavier. Version texte pour « information / laboratoire » : `#1B67A3` (pâle `#E2EFFA`).
- **Turquoise** : `#12A4A8` — le « + » de la marque, barre du bandeau patient, 2e courbe. Version texte `#097277` (pâle `#DFF5F5`) pour l'imagerie, les questions d'avis, l'encadré « mode démonstration ».
- **Gris (neutres)** : `#FFFFFF` (surface) → `#F5F7FA` (fond) → `#EDF1F5` → `#D7DEE6` (traits) → `#586678` (texte secondaire) → `#1A2633` (texte).
- **Semantic** (même sens dans tous les modules, jamais utilisées comme décoration) :
  - urgence / erreur `#B42318` (pâle `#FBE4E1`)
  - attente / avertissement `#9A5B00` (pâle `#FBEFD9`)
  - laboratoire / information `#2563A6` (pâle `#E1ECF8`)
  - succès `#1E7F3E` (pâle `#E0F2E6`)
  - terminé : gris neutre
- **États du patient** : En attente (orange), En consultation (bleu), Au labo (bleu médical), Terminé (gris), Urgence (rouge + barre rouge à gauche de la ligne).
- **Dark mode** : mis de côté. Le produit est clair par défaut. Un mode sombre pour les gardes de nuit pourra être ajouté plus tard, en gardant les mêmes rôles de couleur.

## Spacing
- **Base** : 4 px
- **Densité** : confortable (listes et tableaux lisibles, zones cliquables d'au moins 44 px pour les écrans tactiles).
- **Scale** : 2xs(2) xs(4) sm(8) md(16) lg(24) xl(32) 2xl(48) 3xl(64)

## Layout
- **Approche** : grid-disciplined.
- **Ordinateur** : menu latéral blanc de 220 px (groupes Accueil / Soins / Gestion), zone de travail : titre + indicateur de synchronisation, 4 chiffres du jour, puis tableau.
- **Tablette / petit écran (< 860 px)** : le menu passe au-dessus, chiffres sur 2 colonnes.
- **Mobile** : une colonne, barre d'onglets en bas (patient : Accueil, Rendez-vous, Résultats, Factures ; médecin : Planning, Patients, Labo, Profil). Consultation à distance = carte à bordure en pointillés vert (V2).
- **Max content width** : 1180 px
- **Border radius** : sm:4px, md:8px, lg:12px, full:9999px (puces d'état uniquement)

## Motion
- **Approche** : minimal-fonctionnel.
- **Easing** : enter(ease-out) exit(ease-in) move(ease-in-out)
- **Duration** : micro(50-100ms) court(150-250ms) moyen(250-400ms). Rien au-delà. Respecter `prefers-reduced-motion`.

## Code : Tailwind CSS
Règle du projet (25/12/2026) : le style s'écrit avec **Tailwind CSS** (v4, compilé dans l'application par Vite : aucun CDN, ça marche sans internet). Pas de Bootstrap ni de Materialize.

- **Jetons** : `web/src/styles/base/jetons.css` est la seule source des couleurs, polices, arrondis et ombres. `web/src/styles/tailwind.css` les expose en classes ; la palette par défaut de Tailwind est retirée, donc seules les couleurs de la charte existent : `bg-surface`, `text-encre`, `text-encre-2`, `border-trait`, `bg-accent`, `bg-critique-pale`, `font-donnee`, `rounded-md` (10 px), `rounded-lg` (16 px), `rounded-xl` (18 px), `shadow-carte`…
- **Tailles d'écran** : `sm` 640 px (téléphone → tablette), `md` 821 px (le menu passe à gauche), `lg` 1100 px, `xl` 1366 px. Toujours vérifier téléphone, tablette et ordinateur.
- **Composants Svelte** (`web/src/lib/ui/`) : `Carte`, `TitreCarte`, `PastilleIcone`, `Puce` (prop `ton` : info, succes, attention, critique, neutre), `Encadre`. À utiliser dans les nouveaux écrans.
- **Classes de composants** (`web/src/styles/composants/`) : `.bouton`, `.carte`, `.champ`, `.alerte`, `.puce`, `.tableau`, `.onglets`… toujours valables, écrites avec `@apply` ou en CSS simple.
- **Couches** : base → components → utilities. Une classe Tailwind posée dans un écran gagne toujours sur une classe de composant, sans `!important`.
- **Pas de `<style>` dans les fichiers .svelte** : classes Tailwind dans le balisage. Un fichier dans `web/src/styles/modules/` seulement pour ce qui ne s'écrit pas en classes (impression, SVG, `:has`…).
- À garder : pas de blanc pur, textes nets (pas d'opacité sur le texte), menu sans `position: sticky`, seule la partie droite défile sur ordinateur, onglets qui passent à la ligne.

## Decisions Log
| Date | Décision | Rationale |
|------|----------|-----------|
| 20/10/2026 | Création initiale | /design — SIH multi-cliniques Afrique francophone, ordinateur + mobile |
| 20/10/2026 | Passage en version claire (v2) | christian a trouvé la v1 trop sombre : vert éclairci, menu blanc, mode sombre mis de côté |
| 20/10/2026 | Polices auto-hébergées | Les cliniques doivent fonctionner sans internet |
| 21/10/2026 | Formulaires : cases alignées en haut, colonnes identiques sur toutes les lignes, largeur de travail limitée à 1240 px | Retour de christian : les champs d'une même ligne n'avaient pas la même hauteur |
| 22/10/2026 | Palette bleue : bleu, bleu médical, turquoise, gris (remplace le vert soin et l'ocre) | Choix de christian |
| 22/10/2026 | Logo « K+ stéthoscope » (barre bleu nuit #0A2A50, tubes bleu #2684C4 et turquoise #2CB3B7, croix turquoise) : en-tête, onglet du navigateur et icône du programme Windows | Logo fourni par christian, redessiné en SVG pour rester net à toutes les tailles |
| 22/10/2026 | Plus de barre de couleur sur le bord gauche des cartes (file d'attente, agenda, bandeau patient, avis, ordonnance) : bordure fine et grise partout, l'état se lit dans l'étiquette ou la colonne | Retour de christian : « pas beau » |
| 22/10/2026 | Police Ubuntu partout (titres, texte) et Ubuntu Mono pour les chiffres, à la place de Fraunces, Source Sans 3 et IBM Plex Mono | Choix de christian |
| 22/10/2026 | kassMedical+ s'ouvre dans sa propre fenêtre (kassmedical.exe -fenetre, moteur WebView2 d'Edge) avec l'icône K+ dans la barre des tâches ; manifeste web pour l'installer depuis Chrome ou Edge sur les autres postes | Demande de christian ; la fenêtre Edge « --app » gardait l'icône d'Edge |
| 23/10/2026 | Style « affiche » : menu latéral turquoise en dégradé (#0D8496 → #0A6880, texte blanc), titres bleu marine #13294B, boutons principaux en dégradé turquoise → bleu (#0D8798 → #1A6FC0), cartes plus arrondies (16 px) avec ombre douce, icônes Phosphor (duotone) dans le menu et les tuiles, bandeau de bienvenue sur le tableau de bord | Affiche fournie par christian ; teintes assombries par rapport à l'affiche pour que le texte blanc reste lisible (contraste ≥ 4) |
| 23/10/2026 | Fonds plus doux : fond gris-bleu #E3EBF0, cartes et champs blanc cassé #F5F8FA (au lieu du blanc pur), traits #CBD8E0 | Retour de christian : « le blanc est tellement clair », ça pique les yeux ; contrastes du texte vérifiés (≥ 4,5 pour le texte courant) |
| 23/10/2026 | Cartes en bleu glacé clair (dégradé #EEF7FB → #E0EFF5, bord #C3DCE6), pastilles d'icône turquoise #CDEBF1 | Photo de christian : il veut une couleur claire dans les cartes plutôt que du blanc cassé |
| 25/12/2026 | Passage à Tailwind CSS v4 : jetons branchés sur Tailwind, styles rangés par composant et par module, composants Svelte réutilisables dans `lib/ui`, plus de `<style>` dans les écrans. Apparence inchangée (captures comparées pixel par pixel) | Règle du projet donnée par christian |
