# Plan de développement de la V1 — kassMedical+

*Mis à jour le 20 octobre 2026 · Basé sur le [PRD v0.8](PRD.md) · Technologies : Go + SQLite + Svelte*

> **Avancement** : étape 1 terminée (18/10/2026), étapes 2 à 5 terminées (20/10/2026). La v0.7 ajoute ce qu'on a appris de MedicoSoft (marqué « nouveau » ci-dessous).

> **Comment ça marche.** La V1 est découpée en 15 étapes. Chaque étape ajoute une fonctionnalité que tu peux **tester toi-même** avant qu'on passe à la suivante. Pour lancer une étape, écris par exemple « On commence l'étape 1 » dans le chat du projet. Je code, j'envoie le code sur GitHub, et je te dis quoi tester.

## Partie A : le parcours de consultation (jusqu'au premier pilote)

| # | Étape | Ce que tu pourras tester |
|---|---|---|
| 1 ✅ | **Le socle** : serveur Go, écrans Svelte, base SQLite, connexion avec mot de passe, rôles, journal d'audit | Ouvrir l'application dans le navigateur, se connecter, voir qu'un caissier n'accède pas aux pages du médecin |
| 2 ✅ | **Création et paramétrage d'une clinique** : ton compte d'administrateur kassMedical+ (nouveau), nom, pays, monnaie, logo, services, salles, types de consultation et leurs prix (nouveau), organismes conventionnés (nouveau), comptes du personnel | Te connecter comme administrateur, créer une clinique de test et ses utilisateurs |
| 3 ✅ | **Dossier patient** : fiche complète (post-nom, 3 téléphones, personne à prévenir, commune…), patient privé ou conventionné (nouveau), recherche, antécédents, allergies, groupe sanguin et électrophorèse, constantes vitales avec IMC contrôlé, documents joints (nouveau), désactivation | Enregistrer des patients, les retrouver, voir l'alerte allergie et la courbe des constantes |
| 4 ✅ | **Rendez-vous et file d'attente** : orientation du patient vers un service ou un médecin (nouveau), agenda par médecin, service ou salle ; statuts arrivé, en consultation, sorti | Prendre un rendez-vous, orienter un patient, le suivre de l'accueil jusqu'à la sortie |
| 5 ✅ | **Consultation** : une page en parties repliables (plainte, antécédents, examen physique, diagnostic CIM-10, conduite à tenir…), demande d'examens, avis d'un spécialiste (nouveau), clôture de la consultation (nouveau) | Faire une consultation complète en moins de 3 minutes |
| 6 ✅ | **Synchronisation** : envoi automatique vers le serveur en ligne au retour d'internet ; espace administrateur kassMedical+ en ligne (suspendre ou réactiver une clinique, voir son utilisation) | Couper internet, travailler, rebrancher, et voir les données arriver en ligne |
| 7 ✅ | **Ordonnances et pharmacie** : ordonnance imprimable, catalogue de produits, réception des livraisons, délivrance, vente au comptoir (nouveau), stock, alertes de rupture et de péremption | Prescrire, délivrer, vendre au comptoir, voir le stock baisser et l'alerte apparaître |
| 8 | **Laboratoire et imagerie** : catalogue par familles, file des demandes avec compteurs, numéro labo et étiquettes, prise en charge, saisie et validation des résultats ; demandes d'imagerie avec compte rendu et images (nouveau) | Demander une NFS et une échographie, saisir les résultats, les retrouver dans le dossier |
| 9 | **Facturation et caisse** : facture automatique, actes ajoutés à la main, remise, pro forma, acompte et reste à payer, annulation avec motif (nouveau) ; part des conventionnés facturée à l'organisme avec relevé mensuel (nouveau) ; espèces et carte, francs CFA, franc congolais et dollar, reçu, clôture du jour | Encaisser une journée fictive avec un acompte et un patient conventionné, puis vérifier la clôture |
| 10 | **Import Excel** : patients et stock existants | Importer un fichier de test |
| 11 | **Installation et mise en ligne** : programme d'installation Windows (service Windows, **fait en avance le 21/10/2026**), serveur VPS Windows Server, sauvegardes quotidiennes | Installer kassMedical+ sur un PC Windows comme le ferait une clinique |

➡️ **Premier pilote** : installation dans une première clinique, avec le parcours accueil, consultation, pharmacie, laboratoire et caisse.

## Partie B : le reste de la V1

| # | Étape | Ce que tu pourras tester |
|---|---|---|
| 12 | **Hospitalisation** : carte des lits, admission, transfert, sortie avec son mode (nouveau), alerte de nettoyage | Hospitaliser un patient, le transférer, le faire sortir, voir le lit passer « en nettoyage » puis « libre » |
| 13 | **Soins et suivi du séjour** : plan de prise des médicaments (administré, refusé, reporté), observations datées avec courbe d'évolution, compte rendu opératoire (nouveau) ; frais d'hospitalisation sur la facture | Suivre un séjour avec une opération jusqu'à la facture |
| 14 | **Espace patient** : rendez-vous, résultats validés, ordonnances, factures, lisible sur téléphone | Se connecter comme patient depuis un téléphone |
| 15 | **Tableau de bord** : consultations, occupation des lits, recettes, principaux diagnostics, ruptures | Voir les chiffres de la clinique de test |

➡️ **V1 complète** : déploiement dans les 3 cliniques pilotes.

## Pourquoi cet ordre

- **Le socle d'abord**, parce que la sécurité (rôles, audit, séparation des cliniques) doit être là dès le départ, pas ajoutée à la fin.
- **La synchronisation tôt** (étape 6), parce que c'est la partie la plus délicate. Mieux vaut la tester avec peu de données que la découvrir à la fin.
- **Un pilote avant l'hospitalisation**, pour avoir des retours de vrais utilisateurs le plus vite possible.

## Points à trancher en cours de route

- **Règle des conflits de synchronisation** (étape 6) : je proposerai une règle simple, à valider ensemble.
- **Nom de domaine et VPS** (étape 11) : il faudra louer un VPS Windows Server et, si tu le souhaites, un nom de domaine (par exemple kassmedical.com).
- **Clinique pilote** (après l'étape 11) : laquelle des 3 cliniques commence ?
