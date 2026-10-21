# Design System — kassMedical+

Aperçu visuel : [design-preview.html](design-preview.html) (spécimen, palette, écran ordinateur, écrans mobile).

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
- **Display/Hero** : Fraunces (500–600) — titres de page et nom du patient uniquement. Donne un ton humain au dossier.
- **Body** : Source Sans 3 (400/600/700) — très lisible en petite taille, accents français complets.
- **Data/Tables** : IBM Plex Mono (400/500) avec `tabular-nums` — n° de dossier, constantes, codes CIM-10, heures, montants (FC, FCFA).
- **Code** : IBM Plex Mono.
- **Loading** : polices **auto-hébergées** dans le build Svelte (les cliniques travaillent sans internet). Fichiers à récupérer depuis Google Fonts (licence OFL). Repli : Georgia / Segoe UI / Consolas.
- **Scale** : 12 / 14 / 16 / 20 / 24 / 32 / 44 px. Texte courant 16 px minimum.

## Color
- **Approche** : balanced (une couleur de marque + un accent chaud + des couleurs d'état réservées).
- **Primary — vert soin** : `#0C8571` — marque, bouton principal, page active du menu. Foncé (survol) `#0A6F5E`, pâle `#E2F4EF`.
- **Secondary — ocre** : `#A8661F` — montants, jauges (lits occupés, stock). Pâle `#F6E9D8`.
- **Neutrals** : `#FFFFFF` (surface) → `#F8FBFA` (fond) → `#EEF4F2` → `#DCE6E3` (traits) → `#56696C` (texte secondaire) → `#1A3135` (texte).
- **Semantic** (même sens dans tous les modules, jamais utilisées comme décoration) :
  - urgence / erreur `#B42318` (pâle `#FBE4E1`)
  - attente / avertissement `#9A5B00` (pâle `#FBEFD9`)
  - laboratoire / information `#2563A6` (pâle `#E1ECF8`)
  - succès `#1E7F3E` (pâle `#E0F2E6`)
  - terminé : gris neutre
- **États du patient** : En attente (orange), En consultation (vert soin), Au labo (bleu), Terminé (gris), Urgence (rouge + barre rouge à gauche de la ligne).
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

## Decisions Log
| Date | Décision | Rationale |
|------|----------|-----------|
| 20/10/2026 | Création initiale | /design — SIH multi-cliniques Afrique francophone, ordinateur + mobile |
| 20/10/2026 | Passage en version claire (v2) | christian a trouvé la v1 trop sombre : vert éclairci, menu blanc, mode sombre mis de côté |
| 20/10/2026 | Polices auto-hébergées | Les cliniques doivent fonctionner sans internet |
| 21/10/2026 | Formulaires : cases alignées en haut, colonnes identiques sur toutes les lignes, largeur de travail limitée à 1240 px | Retour de christian : les champs d'une même ligne n'avaient pas la même hauteur |
