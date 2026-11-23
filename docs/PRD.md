# PRD — kassMedical+

*Version 0.8 · 21 octobre 2026 · Validé par christian kalambayi*

> **Comment lire ce document.** Un PRD décrit *quoi* construire et *pourquoi*, pas *comment* le coder. Il s'appuie sur ton cahier des charges (CDCF) et sur tes réponses aux questions de cadrage. Il découpe le projet en **versions** : la V1 doit pouvoir être livrée, testée chez de vraies cliniques, puis améliorée. Les passages marqués **[Hypothèse]** sont des choix que j'ai faits à ta place : corrige-les si besoin.
>
> **Nouveau dans la v0.8** : les applications mobiles (patient, médecin, gestionnaire, administrateur kassMedical+) sont ajoutées en V3.
>
> **Nouveau dans la v0.7** : après l'analyse de MedicoSoft (logiciel utilisé dans une clinique de Kinshasa), cinq fonctions entrent dans la V1 en version simple : patients conventionnés, demandes d'imagerie, compte rendu opératoire, caisse complète (acompte, crédit, remise, pro forma, annulation) et vente en pharmacie au comptoir. La fiche patient, la consultation, le laboratoire et l'hospitalisation sont précisés.
>
> **v0.5** : l'application tourne **en local** dans chaque clinique, sans internet, et se synchronise automatiquement en ligne dès que la connexion revient (section 7).
>
> **v0.4** : kassMedical+ est un **logiciel vendu à des cliniques indépendantes** (on dit aussi « SaaS » : un logiciel en ligne, payé par abonnement). Chaque clinique cliente a son propre espace, totalement séparé des autres. Le dossier patient partagé entre établissements et la direction générale multi-sites sont retirés. Un rôle « administrateur kassMedical+ » est ajouté pour toi.

---

## 1. Problème

**Pour les cliniques.** Dans beaucoup de centres de santé et de cliniques, le parcours du patient repose encore sur des registres papier, des fiches volantes et des tableurs. Les conséquences sont concrètes :

- **Dossiers perdus ou incomplets** : le médecin ne voit pas les allergies ou les antécédents du patient.
- **Attente longue et désordonnée** à l'accueil, sans savoir qui est passé où.
- **Lits mal suivis** : on ne sait pas en temps réel quels lits sont libres.
- **Ruptures de stock** de médicaments découvertes trop tard.
- **Pertes d'argent** : actes non facturés, caisse difficile à contrôler en fin de journée.
- **Peu de chiffres fiables** pour le directeur.

**Pour une petite clinique**, les logiciels hospitaliers existants sont souvent trop chers, trop compliqués, pensés pour l'Europe, ou inutilisables quand internet coupe.

## 2. Solution

kassMedical+ est un **logiciel en ligne vendu par abonnement** à des cliniques et centres de santé indépendants d'Afrique francophone. Une clinique s'inscrit, on configure son espace (pays, monnaie, services, lits, tarifs), et son personnel peut commencer à travailler.

Dans chaque clinique, l'application suit le patient **de l'accueil jusqu'à la caisse** :

1. L'accueil enregistre le patient et le place dans la file d'attente.
2. L'infirmier prend les constantes.
3. Le médecin consulte, pose un diagnostic, prescrit des médicaments ou des examens, et peut décider d'une hospitalisation.
4. Le laboratoire saisit les résultats, qui arrivent directement dans le dossier.
5. La pharmacie délivre les médicaments et le stock se met à jour.
6. Si le patient est hospitalisé, on lui attribue un lit et les infirmiers suivent ses soins jusqu'à la sortie.
7. La caisse encaisse une facture générée automatiquement.
8. Le patient retrouve ses rendez-vous, résultats et factures dans son espace personnel.
9. Le directeur suit l'activité de sa clinique sur un tableau de bord.

**Chaque clinique est isolée** : elle ne voit que ses propres patients, son personnel et ses chiffres. Aucune donnée n'est partagée entre deux cliniques clientes. Dans chaque clinique, chaque utilisateur ne voit que ce dont il a besoin (le caissier ne voit pas les diagnostics), et chaque action est tracée.

## 3. Utilisateurs cibles

**Les clients** : des cliniques et centres de santé indépendants, de petite ou moyenne taille.

**Utilisateurs dans une clinique cliente**

| Rôle | Ce qu'il fait dans l'application (V1) |
|---|---|
| Accueil / Secrétariat | Crée et recherche les patients, gère les rendez-vous et la file d'attente |
| Infirmier / Sage-femme | Saisit les constantes, suit les soins et l'administration des médicaments en hospitalisation |
| Médecin | Consulte le dossier, saisit la consultation, prescrit, hospitalise |
| Technicien de laboratoire | Reçoit les demandes, saisit et valide les résultats |
| Pharmacien | Délivre les ordonnances, gère le stock |
| Caissier | Encaisse, édite les reçus, clôture la caisse |
| Directeur de la clinique | Paramètre sa clinique, gère ses utilisateurs, consulte les statistiques |
| Patient | Consulte son espace personnel : rendez-vous, résultats validés, ordonnances, factures |

**Utilisateur côté kassMedical+**

| Rôle | Ce qu'il fait |
|---|---|
| Administrateur kassMedical+ (toi) | Crée les espaces des nouvelles cliniques, suspend ou réactive un abonnement, voit combien chaque clinique utilise l'application. **Ne voit pas les données médicales des patients.** |

**Contexte**
- **Clients pilotes** : 3 cliniques au départ. **[Hypothèse]** environ 30 lits chacune au maximum.
- **Connexion internet variable** : l'application tourne en local dans chaque clinique, et se synchronise automatiquement en ligne quand internet est disponible (voir section 7).
- **[Hypothèse]** Une clinique cliente = un seul site en V1. Une clinique qui a plusieurs sites (une annexe, par exemple) sera gérée en V2.
- **Pays cibles** : RD Congo, Congo-Brazzaville, Côte d'Ivoire, Cameroun, Sénégal et Togo. Ce sont tous des pays francophones : l'interface est en français.

| Pays | Monnaie |
|---|---|
| RD Congo | Franc congolais (CDF), et dollar américain (USD), très utilisé |
| Congo-Brazzaville, Cameroun | Franc CFA d'Afrique centrale (XAF) |
| Côte d'Ivoire, Sénégal, Togo | Franc CFA d'Afrique de l'Ouest (XOF) |

## 4. User Stories (V1)

Une *user story* est une phrase simple : « En tant que [rôle], je veux [action] pour [bénéfice] ».

**Mise en route d'une nouvelle clinique**
- En tant qu'administrateur kassMedical+, j'ai mon propre compte, séparé des comptes des cliniques.
- En tant qu'administrateur kassMedical+, je veux créer l'espace d'une nouvelle clinique (nom, pays, monnaie, logo) et son premier compte directeur.
- En tant que directeur, je veux paramétrer ma clinique : services, salles, lits, tarifs, liste de médicaments, examens de laboratoire.
- En tant que directeur, je veux importer ma liste de patients et mon stock existants depuis un fichier Excel, pour ne pas tout ressaisir.
- En tant qu'administrateur kassMedical+, je veux suspendre l'accès d'une clinique qui ne paie plus son abonnement, sans effacer ses données.

**Patients et dossier médical** (Module 1 du CDCF)
- En tant que réceptionniste, je veux créer une fiche patient avec un identifiant unique dans ma clinique, pour ne jamais créer de doublon. La fiche contient : nom, post-nom et prénom, sexe, date et lieu de naissance, nationalité, jusqu'à 3 téléphones, e-mail, profession, état civil, ville, commune et adresse, personne à prévenir et son téléphone, autre numéro de dossier (cahier, autre logiciel, autre centre) s'il en a un.
- En tant que réceptionniste, je veux indiquer si le patient est **privé** ou **conventionné**, et dans ce cas l'organisme qui le prend en charge (entreprise, mutuelle), en gardant l'historique des changements.
- En tant que réceptionniste, je veux joindre des documents au dossier (scan, PDF, photo) et désactiver un patient sans effacer son dossier.
- En tant que réceptionniste, je veux retrouver un patient par nom, téléphone ou identifiant en quelques secondes.
- En tant que médecin, je veux voir les allergies du patient en alerte bien visible pour éviter une erreur de prescription.
- En tant que médecin, je veux noter le groupe sanguin, l'électrophorèse de l'hémoglobine (drépanocytose) et le médecin traitant du patient.
- En tant qu'infirmier, je veux saisir les constantes (température, tension, pouls, fréquence respiratoire, SpO₂, glycémie, poids, taille, périmètres crânien et abdominal) et voir leur évolution dans le temps. L'IMC et la pression artérielle moyenne sont calculés seulement si les valeurs nécessaires sont saisies, et une valeur anormale s'affiche en couleur.

**Accueil et file d'attente** (Module 2)
- En tant que réceptionniste, je veux prendre un rendez-vous dans l'agenda d'un médecin, d'un service ou d'une salle.
- En tant que réceptionniste, je veux orienter le patient vers un service ou un médecin ; le type de consultation choisi détermine son prix.
- En tant que réceptionniste, je veux voir en temps réel le statut de chaque patient (arrivé, en consultation, sorti).

**Consultations** (Module 3)
- En tant que médecin, je veux saisir ma consultation sur une seule page, en parties repliables : plainte, antécédents, mode de vie, histoire de la maladie, interrogatoire, examen physique, examens demandés, diagnostics (avec recherche dans la CIM-10), soins et traitements, conduite à tenir, ordonnance de sortie. Seules les parties essentielles sont ouvertes par défaut.
- En tant que médecin, je veux demander l'avis d'un confrère spécialiste sur une consultation.
- En tant que médecin, je veux clôturer ma consultation ; une consultation restée ouverte me sera rappelée.
- En tant que médecin, je veux demander un examen de laboratoire qui arrive directement chez le technicien, en le choisissant dans un catalogue rangé par familles (sérologie, hématologie, biochimie, hormonologie, bactériologie…).
- En tant que médecin, je veux demander un examen d'imagerie (échographie, cystoscopie…) ; le compte rendu et les images arrivent dans le dossier.

**Ordonnances et pharmacie** (Module 4)
- En tant que médecin, je veux rédiger une ordonnance (médicament, dose, voie, fréquence, durée) et l'imprimer.
- En tant que pharmacien, je veux valider et délivrer une ordonnance, et que le stock baisse automatiquement.
- En tant que pharmacien, je veux vendre des médicaments au comptoir à une personne qui n'a pas de dossier patient.
- En tant que pharmacien, je veux tenir un catalogue de produits (famille, code, nom commercial, nom générique, dosage, unité de vente) et enregistrer les livraisons reçues.
- En tant que pharmacien, je veux être alerté quand un médicament passe sous son stock de sécurité ou approche de sa date de péremption.

**Laboratoire** (Module 5, sans imagerie)
- En tant que technicien, je veux voir la liste des examens demandés, les prendre en charge, saisir les résultats et les faire valider par le biologiste. Chaque demande a un numéro de laboratoire et des étiquettes imprimables pour les tubes. Des compteurs montrent les demandes à prendre en charge, en attente de résultat et en attente de validation.
- En tant que médecin, je veux retrouver ces résultats dans le dossier du patient.
- En tant que directeur, je veux choisir dans un catalogue les examens que fait ma clinique, avec leurs tarifs et leurs valeurs normales. Le catalogue de départ contient les examens courants : NFS, goutte épaisse et test rapide du paludisme, glycémie, groupe sanguin et rhésus, test VIH, Widal, examen d'urine (ECBU), examen des selles, test de grossesse, créatinine et transaminases.

**Hospitalisation** (Module 6)
- En tant qu'infirmier, je veux voir la carte des lits avec leur statut (libre, occupé, en nettoyage, réservé).
- En tant que médecin, je veux admettre un patient, le transférer d'un service à un autre et prononcer sa sortie.
- En tant qu'agent d'hygiène, je veux être prévenu quand un patient sort, pour nettoyer la chambre et la remettre « libre ».
- En tant qu'infirmier, je veux voir le plan de prise des médicaments de mes patients et noter chaque prise (administré, refusé, reporté).
- En tant qu'infirmier, je veux tenir le dossier de soins (observations datées, soins réalisés) pendant le séjour, avec une courbe de l'évolution de l'état du patient.
- En tant que chirurgien, je veux rédiger le compte rendu opératoire (équipe, indication, acte, anesthésie, déroulement) à partir d'un modèle, dans le dossier d'hospitalisation.
- En tant que médecin, je veux prononcer la sortie avec son mode (guéri, transféré, contre avis médical, décédé…).

**Facturation et caisse** (Module 8, sans assurances)
- En tant que caissier, je veux une facture qui regroupe automatiquement consultation, examens, médicaments et frais d'hospitalisation.
- En tant que caissier, je veux ajouter un acte à la main (recherche par code ou par nom), accorder une remise autorisée, et éditer une facture pro forma (devis).
- En tant que caissier, je veux encaisser un acompte et noter la date prévue pour le reste ; les montants dus restent visibles jusqu'à leur paiement.
- En tant que caissier, je veux annuler une facture avec un motif ; elle reste visible dans la liste des factures annulées.
- En tant que caissier, je veux que la part d'un patient conventionné soit facturée à son organisme, avec un relevé mensuel par organisme.
- En tant que caissier, je veux encaisser en espèces ou par carte et imprimer un reçu au nom et logo de ma clinique.
- En tant que caissier, je veux clôturer ma caisse en fin de journée avec le total par mode de paiement.

**Espace patient**
- En tant que patient, je veux voir mes prochains rendez-vous.
- En tant que patient, je veux consulter mes résultats de laboratoire une fois validés, mes ordonnances et mes factures.

**Statistiques et administration de la clinique**
- En tant que directeur, je veux créer des comptes utilisateurs et leur attribuer un rôle.
- En tant que directeur, je veux un tableau de bord : consultations du jour et du mois, taux d'occupation des lits, recettes, principaux diagnostics, médicaments en rupture.
- En tant que directeur, je veux consulter l'historique de qui a fait quoi et quand (journal d'audit).

## 5. Critères de succès

On saura que la V1 fonctionne si, après 3 mois d'utilisation dans les 3 cliniques pilotes :

- Une nouvelle clinique est **opérationnelle en moins d'une journée** après son inscription.
- **100 %** des patients reçus ont une fiche dans l'application (fin du registre papier).
- Le temps pour **retrouver un dossier** passe sous **30 secondes**.
- Le statut des lits est **à jour en permanence**.
- **Aucun écart** non expliqué entre la caisse et les factures lors des clôtures journalières.
- **Aucune donnée perdue** après une coupure internet.
- **Aucune fuite** de données d'une clinique vers une autre.
- Un médecin saisit une consultation complète en **moins de 3 minutes**.
- Les 3 cliniques pilotes **veulent continuer** et payer l'abonnement.

## 6. Hors périmètre (ce que la V1 ne fait pas)

Ces fonctionnalités du CDCF sont importantes mais repoussées, pour livrer une première version solide.

| Repoussé | Version visée | Raison |
|---|---|---|
| Paiement mobile (Mobile Money) | V2 | Ton choix |
| Téléconsultation | V2 | Ton choix |
| Clinique cliente avec plusieurs sites | V2 | Rare chez les premiers clients |
| Paiement en ligne de l'abonnement par les cliniques | V2 | En V1, tu factures et encaisses les abonnements toi-même, hors application |
| Alertes automatiques d'interactions médicamenteuses et contre-indications | V2 | Nécessite une base de données médicamenteuse fiable et à jour |
| Imagerie avancée (lien direct avec les appareils, visionneuse d'images médicales) | V2 | En V1, on demande l'examen et on joint le compte rendu et les images |
| Assurances avec règles complexes (plafonds, accords préalables, facturation électronique) | V2 | En V1, conventions simples : organisme payeur et relevé mensuel |
| Comptabilité : dépenses, comptes bancaires, solde de trésorerie | V2 | La V1 couvre l'argent reçu des patients |
| Plusieurs pharmacies ou dépôts de stock dans une clinique | V2 | Une seule pharmacie en V1 |
| Régimes alimentaires et suivi hôtelier | V2 | Secondaire par rapport aux soins |
| Urgences et triage, planning du bloc opératoire (Module 7) ; le compte rendu opératoire est en V1 | V3 | Flux très spécifiques, à concevoir avec les équipes concernées |
| RH, pointage, gardes et paie (Module 9) | V3 | C'est presque un second logiciel ; la paie dépend du droit du travail de chaque pays |
| Applications mobiles (Android et iPhone) : patient (rendez-vous, résultats, ordonnances, factures), médecin (sa file, ses patients, ses consultations), gestionnaire de la clinique (activité, recettes, stock), administrateur kassMedical+ (suivi de toutes les cliniques, abonnements, suspensions) | V3 | Choix de christian (21/10/2026). D'ici là, tout passe par le navigateur, et l'espace patient est lisible sur téléphone |

## 7. Décisions d'implémentation

Ce sont des orientations techniques, que je préciserai au moment de coder.

- **Technologies retenues** (validé par christian le 18/10/2026) : **Go** pour le serveur (un seul fichier exécutable, lancé comme service Windows), **SQLite** pour la base de données (un fichier par clinique, en local comme en ligne), **Svelte** pour les écrans. Le serveur en ligne de kassMedical+ tourne sur un **VPS Windows Server**.

- **Application web** accessible depuis un navigateur, adaptée aux ordinateurs et tablettes. L'espace patient doit être lisible sur téléphone.
- **Une seule application pour toutes les cliniques** (on dit « multi-clients » ou « multi-tenant ») : chaque donnée appartient à une clinique, et le système empêche techniquement une clinique de voir les données d'une autre. C'est l'exigence de sécurité numéro un.
- **L'application tourne en local dans chaque clinique** : elle est installée sur un ordinateur-serveur de la clinique, avec sa propre base de données. Tous les postes de la clinique (accueil, médecins, caisse, tablettes) s'y connectent par le réseau local (câble ou Wi-Fi), **sans avoir besoin d'internet**. Une coupure internet ne bloque donc rien : toute la clinique continue de travailler normalement.
- **Synchronisation automatique** : dès que la connexion internet revient, les données de la clinique sont envoyées automatiquement vers le serveur en ligne de kassMedical+, sans action du personnel. Cette copie en ligne sert de sauvegarde, permet à l'espace patient et à l'administrateur kassMedical+ de fonctionner, et permet de restaurer la clinique si son ordinateur-serveur tombe en panne.
- **Conflits** : si une même donnée a été modifiée des deux côtés pendant la coupure, une règle claire décide quelle version garder, et rien n'est perdu (l'ancienne version reste dans l'historique).
- **Adaptable par pays** : chaque clinique a son pays, sa monnaie, ses tarifs, son logo et sa numérotation de factures. En RD Congo, la caisse accepte le franc congolais et le dollar, avec un taux de change saisi chaque jour.
- **Données de santé** : chacun des 6 pays a ses propres règles sur la protection des données personnelles. Il faudra les vérifier avant la mise en service, en particulier sur le lieu où les données sont hébergées. Un contrat avec chaque clinique précisera qui est responsable des données.
- **Rôles et permissions (RBAC)** : chaque rôle de la section 3 a des droits précis ; un secrétaire ne voit pas les diagnostics, un médecin ne touche pas la comptabilité, un patient ne voit que son propre dossier, l'administrateur kassMedical+ ne voit pas les dossiers médicaux.
- **Journal d'audit** : toute consultation, modification de dossier ou annulation de facture est enregistrée avec la date, l'heure et l'utilisateur. Rien n'est supprimé définitivement.
- **Sécurité** : données chiffrées en transit et au repos, mots de passe robustes, déconnexion automatique après inactivité, sauvegardes quotidiennes, et possibilité de rendre à une clinique toutes ses données si elle quitte le service.
- **Paiement par carte** : en V1, le caissier enregistre le paiement fait sur le terminal bancaire ; l'application n'est pas reliée au terminal.
- **Référentiels** : CIM-10 pour les diagnostics ; liste de médicaments, examens et tarifs paramétrables par chaque clinique.
- **Impressions** : ordonnance, résultat de laboratoire, facture et reçu, au format A4 et ticket de caisse, avec l'en-tête de la clinique.

## 8. Notes complémentaires

**Point d'attention** : cette V1 est ambitieuse. On peut la livrer en deux étapes : d'abord le parcours de consultation (accueil, consultation, pharmacie, laboratoire, caisse), installé dans une première clinique pilote ; puis l'hospitalisation et l'espace patient.

**Organisation du développement** : christian donne les instructions et valide, Claude écrit le code. Le travail avance par petites étapes : une fonctionnalité à la fois, que christian teste avant de passer à la suivante. Le code sera stocké sur GitHub, ce qui garde l'historique de chaque modification.

**Modèle économique [Hypothèse]** : abonnement mensuel par clinique, éventuellement selon la taille (nombre de lits ou d'utilisateurs). Les prix restent à fixer et ne changent pas ce qu'on construit en V1.

**Lien avec le cahier des charges** : le CDCF reste la vision complète du produit (V1 + V2 + V3). Ce PRD décrit le chemin pour y arriver, en commençant par la V1.

**Prochaines étapes suggérées** :
1. Valider ce PRD.
2. Créer un dépôt GitHub pour le code et le relier au projet.
3. Choisir les technologies et découper la V1 en étapes de développement.
4. Dessiner les maquettes des écrans principaux (accueil, consultation, carte des lits, caisse).
5. Commencer à coder, en commençant par la création d'une clinique et le dossier patient.
