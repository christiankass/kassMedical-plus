package clinique

// migrations contient les évolutions successives du schéma d'une base de
// clinique. On n'en modifie jamais une déjà publiée : on en ajoute une
// nouvelle à la fin. PRAGMA user_version retient la dernière appliquée.
var migrations = []string{
	// 1 : socle (étape 1)
	`
CREATE TABLE clinique (
	code    TEXT PRIMARY KEY,
	nom     TEXT NOT NULL,
	cree_le TEXT NOT NULL
);

CREATE TABLE utilisateurs (
	id                INTEGER PRIMARY KEY,
	identifiant       TEXT NOT NULL UNIQUE COLLATE NOCASE,
	nom_complet       TEXT NOT NULL,
	role              TEXT NOT NULL,
	mot_de_passe_hash TEXT NOT NULL,
	actif             INTEGER NOT NULL DEFAULT 1,
	echecs_connexion  INTEGER NOT NULL DEFAULT 0,
	bloque_jusqua     TEXT,
	cree_le           TEXT NOT NULL
);

CREATE TABLE sessions (
	jeton_hash        TEXT PRIMARY KEY,
	utilisateur_id    INTEGER NOT NULL REFERENCES utilisateurs(id),
	cree_le           TEXT NOT NULL,
	derniere_activite TEXT NOT NULL
);

CREATE TABLE journal_audit (
	id             INTEGER PRIMARY KEY,
	horodatage     TEXT NOT NULL,
	utilisateur_id INTEGER,
	identifiant    TEXT NOT NULL,
	action         TEXT NOT NULL,
	cible          TEXT NOT NULL DEFAULT '',
	details        TEXT NOT NULL DEFAULT '',
	adresse_ip     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX journal_audit_horodatage ON journal_audit(horodatage);

-- Le journal d'audit ne peut être ni modifié ni effacé.
CREATE TRIGGER journal_audit_pas_de_modification BEFORE UPDATE ON journal_audit
BEGIN SELECT RAISE(ABORT, 'le journal d''audit ne peut pas être modifié'); END;
CREATE TRIGGER journal_audit_pas_de_suppression BEFORE DELETE ON journal_audit
BEGIN SELECT RAISE(ABORT, 'le journal d''audit ne peut pas être effacé'); END;
`,
	// 2 : paramétrage de la clinique (étape 2)
	`
ALTER TABLE clinique ADD COLUMN pays TEXT NOT NULL DEFAULT '';
ALTER TABLE clinique ADD COLUMN monnaie TEXT NOT NULL DEFAULT '';
ALTER TABLE clinique ADD COLUMN monnaie_secondaire TEXT NOT NULL DEFAULT '';
ALTER TABLE clinique ADD COLUMN adresse TEXT NOT NULL DEFAULT '';
ALTER TABLE clinique ADD COLUMN telephone TEXT NOT NULL DEFAULT '';
ALTER TABLE clinique ADD COLUMN logo BLOB;
ALTER TABLE clinique ADD COLUMN logo_type TEXT NOT NULL DEFAULT '';

-- On n'efface jamais une ligne de paramétrage : on la désactive (actif = 0),
-- pour que les anciennes factures et consultations restent lisibles.
CREATE TABLE services (
	id      INTEGER PRIMARY KEY,
	nom     TEXT NOT NULL UNIQUE COLLATE NOCASE,
	actif   INTEGER NOT NULL DEFAULT 1,
	cree_le TEXT NOT NULL
);

CREATE TABLE salles (
	id         INTEGER PRIMARY KEY,
	nom        TEXT NOT NULL UNIQUE COLLATE NOCASE,
	service_id INTEGER REFERENCES services(id),
	actif      INTEGER NOT NULL DEFAULT 1,
	cree_le    TEXT NOT NULL
);

-- Prix en unités de la monnaie principale de la clinique (sans centimes).
CREATE TABLE types_consultation (
	id         INTEGER PRIMARY KEY,
	nom        TEXT NOT NULL UNIQUE COLLATE NOCASE,
	service_id INTEGER REFERENCES services(id),
	prix       INTEGER NOT NULL CHECK (prix >= 0),
	actif      INTEGER NOT NULL DEFAULT 1,
	cree_le    TEXT NOT NULL
);

-- Organismes qui prennent en charge des patients conventionnés.
CREATE TABLE organismes (
	id                   INTEGER PRIMARY KEY,
	nom                  TEXT NOT NULL UNIQUE COLLATE NOCASE,
	type                 TEXT NOT NULL CHECK (type IN ('entreprise', 'mutuelle', 'autre')),
	telephone            TEXT NOT NULL DEFAULT '',
	adresse              TEXT NOT NULL DEFAULT '',
	taux_prise_en_charge INTEGER NOT NULL DEFAULT 100 CHECK (taux_prise_en_charge BETWEEN 0 AND 100),
	actif                INTEGER NOT NULL DEFAULT 1,
	cree_le              TEXT NOT NULL
);
`,
	// 3 : dossier patient (étape 3)
	`
CREATE TABLE patients (
	id                INTEGER PRIMARY KEY,
	-- Numéro unique dans la clinique, par exemple KM-2026-00412.
	numero            TEXT NOT NULL UNIQUE,
	nom               TEXT NOT NULL,
	post_nom          TEXT NOT NULL DEFAULT '',
	prenom            TEXT NOT NULL DEFAULT '',
	sexe              TEXT NOT NULL CHECK (sexe IN ('F', 'M')),
	date_naissance    TEXT NOT NULL DEFAULT '', -- AAAA-MM-JJ, vide si inconnue
	lieu_naissance    TEXT NOT NULL DEFAULT '',
	nationalite       TEXT NOT NULL DEFAULT '',
	telephone1        TEXT NOT NULL DEFAULT '',
	telephone2        TEXT NOT NULL DEFAULT '',
	telephone3        TEXT NOT NULL DEFAULT '',
	email             TEXT NOT NULL DEFAULT '',
	profession        TEXT NOT NULL DEFAULT '',
	etat_civil        TEXT NOT NULL DEFAULT '',
	ville             TEXT NOT NULL DEFAULT '',
	commune           TEXT NOT NULL DEFAULT '',
	adresse           TEXT NOT NULL DEFAULT '',
	contact_nom       TEXT NOT NULL DEFAULT '', -- personne à prévenir
	contact_telephone TEXT NOT NULL DEFAULT '',
	numero_fosa       TEXT NOT NULL DEFAULT '',
	-- Texte de recherche : noms sans accents, numéro et chiffres des téléphones.
	recherche         TEXT NOT NULL DEFAULT '',
	actif             INTEGER NOT NULL DEFAULT 1,
	cree_le           TEXT NOT NULL,
	cree_par          TEXT NOT NULL,
	modifie_le        TEXT NOT NULL
);
CREATE INDEX patients_recherche ON patients(recherche);

-- Historique des prises en charge : la ligne la plus récente est la
-- prise en charge actuelle. organisme_id vide = patient privé.
CREATE TABLE prises_en_charge (
	id             INTEGER PRIMARY KEY,
	patient_id     INTEGER NOT NULL REFERENCES patients(id),
	organisme_id   INTEGER REFERENCES organismes(id),
	matricule      TEXT NOT NULL DEFAULT '', -- numéro d'employé ou d'adhérent
	depuis         TEXT NOT NULL,
	enregistre_par TEXT NOT NULL
);
CREATE INDEX prises_en_charge_patient ON prises_en_charge(patient_id);

-- Informations médicales (médecins et infirmiers seulement).
CREATE TABLE dossiers_medicaux (
	patient_id               INTEGER PRIMARY KEY REFERENCES patients(id),
	groupe_sanguin           TEXT NOT NULL DEFAULT '',
	electrophorese           TEXT NOT NULL DEFAULT '', -- AA, AS, SS, SC…
	medecin_traitant         TEXT NOT NULL DEFAULT '',
	antecedents_medicaux     TEXT NOT NULL DEFAULT '',
	antecedents_chirurgicaux TEXT NOT NULL DEFAULT '',
	antecedents_familiaux    TEXT NOT NULL DEFAULT '',
	antecedents_gyneco       TEXT NOT NULL DEFAULT '',
	mode_de_vie              TEXT NOT NULL DEFAULT '',
	modifie_le               TEXT NOT NULL,
	modifie_par              TEXT NOT NULL
);

CREATE TABLE allergies (
	id         INTEGER PRIMARY KEY,
	patient_id INTEGER NOT NULL REFERENCES patients(id),
	substance  TEXT NOT NULL,
	reaction   TEXT NOT NULL DEFAULT '',
	gravite    TEXT NOT NULL CHECK (gravite IN ('legere', 'moderee', 'severe')),
	actif      INTEGER NOT NULL DEFAULT 1,
	cree_le    TEXT NOT NULL,
	cree_par   TEXT NOT NULL
);
CREATE INDEX allergies_patient ON allergies(patient_id);

-- Constantes vitales. Une valeur non mesurée reste vide (NULL).
CREATE TABLE constantes (
	id                  INTEGER PRIMARY KEY,
	patient_id          INTEGER NOT NULL REFERENCES patients(id),
	prise_le            TEXT NOT NULL,
	temperature         REAL,    -- °C
	tension_systolique  INTEGER, -- mmHg
	tension_diastolique INTEGER, -- mmHg
	pouls               INTEGER, -- battements par minute
	frequence_resp      INTEGER, -- respirations par minute
	spo2                INTEGER, -- %
	glycemie            REAL,    -- g/L
	poids               REAL,    -- kg
	taille              REAL,    -- cm
	perimetre_cranien   REAL,    -- cm
	perimetre_abdominal REAL,    -- cm
	saisi_par           TEXT NOT NULL
);
CREATE INDEX constantes_patient ON constantes(patient_id, prise_le);

CREATE TABLE documents (
	id          INTEGER PRIMARY KEY,
	patient_id  INTEGER NOT NULL REFERENCES patients(id),
	nom_fichier TEXT NOT NULL,
	type        TEXT NOT NULL,
	taille      INTEGER NOT NULL,
	contenu     BLOB NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	actif       INTEGER NOT NULL DEFAULT 1,
	cree_le     TEXT NOT NULL,
	cree_par    TEXT NOT NULL
);
CREATE INDEX documents_patient ON documents(patient_id);
`,

	// 4 : rendez-vous et file d'attente (étape 4)
	`
CREATE TABLE rendez_vous (
	id                   INTEGER PRIMARY KEY,
	patient_id           INTEGER NOT NULL REFERENCES patients(id),
	debut                TEXT NOT NULL,             -- heure locale, AAAA-MM-JJTHH:MM
	duree                INTEGER NOT NULL,          -- minutes
	medecin_id           INTEGER REFERENCES utilisateurs(id),
	service_id           INTEGER REFERENCES services(id),
	salle_id             INTEGER REFERENCES salles(id),
	type_consultation_id INTEGER REFERENCES types_consultation(id),
	motif                TEXT NOT NULL DEFAULT '',
	statut               TEXT NOT NULL DEFAULT 'prevu'
		CHECK (statut IN ('prevu', 'arrive', 'absent', 'annule')),
	cree_le              TEXT NOT NULL,
	cree_par             TEXT NOT NULL,
	modifie_le           TEXT NOT NULL,
	modifie_par          TEXT NOT NULL
);
CREATE INDEX rendez_vous_debut ON rendez_vous(debut);
CREATE INDEX rendez_vous_patient ON rendez_vous(patient_id, debut);

-- Un passage est la venue d'un patient un jour donné, de son arrivée à
-- sa sortie : c'est une ligne de la file d'attente.
CREATE TABLE passages (
	id                   INTEGER PRIMARY KEY,
	jour                 TEXT NOT NULL,             -- AAAA-MM-JJ, heure locale
	numero               INTEGER NOT NULL,          -- numéro d'ordre du jour
	patient_id           INTEGER NOT NULL REFERENCES patients(id),
	rendez_vous_id       INTEGER REFERENCES rendez_vous(id),
	medecin_id           INTEGER REFERENCES utilisateurs(id),
	service_id           INTEGER REFERENCES services(id),
	salle_id             INTEGER REFERENCES salles(id),
	type_consultation_id INTEGER REFERENCES types_consultation(id),
	prix                 INTEGER NOT NULL DEFAULT 0, -- prix du type de consultation au moment de l'arrivée
	motif                TEXT NOT NULL DEFAULT '',
	statut               TEXT NOT NULL DEFAULT 'attente'
		CHECK (statut IN ('attente', 'consultation', 'sorti', 'parti')),
	arrive_le            TEXT NOT NULL,
	appele_le            TEXT,
	sorti_le             TEXT,
	cree_par             TEXT NOT NULL,
	UNIQUE (jour, numero)
);
CREATE INDEX passages_jour ON passages(jour, statut);
CREATE INDEX passages_patient ON passages(patient_id);
`,

	// 5 : consultations (étape 5)
	`
CREATE TABLE consultations (
	id                INTEGER PRIMARY KEY,
	patient_id        INTEGER NOT NULL REFERENCES patients(id),
	passage_id        INTEGER REFERENCES passages(id),
	medecin_id        INTEGER NOT NULL REFERENCES utilisateurs(id),
	statut            TEXT NOT NULL DEFAULT 'ouverte' CHECK (statut IN ('ouverte', 'cloturee')),
	plainte           TEXT NOT NULL DEFAULT '',
	histoire          TEXT NOT NULL DEFAULT '',
	interrogatoire    TEXT NOT NULL DEFAULT '',
	examen_physique   TEXT NOT NULL DEFAULT '',
	soins             TEXT NOT NULL DEFAULT '',
	conduite          TEXT NOT NULL DEFAULT '',
	ordonnance_sortie TEXT NOT NULL DEFAULT '',
	commence_le       TEXT NOT NULL,
	modifie_le        TEXT NOT NULL,
	cloture_le        TEXT
);
CREATE INDEX consultations_patient ON consultations(patient_id, commence_le);
CREATE INDEX consultations_medecin ON consultations(medecin_id, statut);

-- Diagnostics d'une consultation : code CIM-10 (ou vide) et libellé.
CREATE TABLE diagnostics (
	id              INTEGER PRIMARY KEY,
	consultation_id INTEGER NOT NULL REFERENCES consultations(id),
	code            TEXT NOT NULL DEFAULT '',
	libelle         TEXT NOT NULL,
	principal       INTEGER NOT NULL DEFAULT 0,
	ordre           INTEGER NOT NULL
);
CREATE INDEX diagnostics_consultation ON diagnostics(consultation_id);
CREATE INDEX diagnostics_code ON diagnostics(code);

-- Examens demandés (laboratoire ou imagerie). Le laboratoire les reçoit
-- à l'étape 8.
CREATE TABLE demandes_examens (
	id              INTEGER PRIMARY KEY,
	consultation_id INTEGER NOT NULL REFERENCES consultations(id),
	patient_id      INTEGER NOT NULL REFERENCES patients(id),
	type            TEXT NOT NULL CHECK (type IN ('labo', 'imagerie')),
	code            TEXT NOT NULL DEFAULT '',
	libelle         TEXT NOT NULL,
	famille         TEXT NOT NULL DEFAULT '',
	urgent          INTEGER NOT NULL DEFAULT 0,
	note            TEXT NOT NULL DEFAULT '',
	statut          TEXT NOT NULL DEFAULT 'demande' CHECK (statut IN ('demande', 'annule')),
	demande_le      TEXT NOT NULL,
	demande_par     TEXT NOT NULL
);
CREATE INDEX demandes_examens_statut ON demandes_examens(type, statut, demande_le);
CREATE INDEX demandes_examens_consultation ON demandes_examens(consultation_id);

-- Avis demandé à un confrère sur une consultation.
CREATE TABLE avis (
	id              INTEGER PRIMARY KEY,
	consultation_id INTEGER NOT NULL REFERENCES consultations(id),
	demandeur_id    INTEGER NOT NULL REFERENCES utilisateurs(id),
	medecin_id      INTEGER NOT NULL REFERENCES utilisateurs(id),
	question        TEXT NOT NULL,
	reponse         TEXT NOT NULL DEFAULT '',
	demande_le      TEXT NOT NULL,
	repondu_le      TEXT
);
CREATE INDEX avis_medecin ON avis(medecin_id, repondu_le);
`,
	// 6 : synchronisation avec le serveur en ligne (étape 6)
	`
-- Chaque ligne ajoutée, modifiée ou effacée est notée ici par des
-- déclencheurs (voir le paquet synchro), puis envoyée au serveur en ligne.
CREATE TABLE synchro_journal (
	id      INTEGER PRIMARY KEY,
	tableau TEXT NOT NULL,
	ligne   INTEGER NOT NULL
);

-- État de la liaison avec le serveur en ligne (une seule ligne).
CREATE TABLE synchro_etat (
	id               INTEGER PRIMARY KEY CHECK (id = 1),
	adresse          TEXT NOT NULL DEFAULT '',
	cle              TEXT NOT NULL DEFAULT '',
	tout_envoyer     INTEGER NOT NULL DEFAULT 1,
	suspendue        INTEGER NOT NULL DEFAULT 0,
	motif_suspension TEXT NOT NULL DEFAULT '',
	derniere_synchro TEXT NOT NULL DEFAULT '',
	derniere_erreur  TEXT NOT NULL DEFAULT ''
);
INSERT INTO synchro_etat (id) VALUES (1);
`,
	// 7 : ordonnances et pharmacie (étape 7)
	`
-- Catalogue de la pharmacie. Les quantités sont comptées dans l'unité de
-- vente (comprimé, flacon, boîte…) ; le prix de vente est en monnaie de
-- la clinique, sans décimales.
CREATE TABLE produits (
	id             INTEGER PRIMARY KEY,
	code           TEXT NOT NULL UNIQUE COLLATE NOCASE,
	nom            TEXT NOT NULL,              -- nom commercial
	generique      TEXT NOT NULL DEFAULT '',   -- DCI
	dosage         TEXT NOT NULL DEFAULT '',
	forme          TEXT NOT NULL DEFAULT '',   -- comprimé, sirop, injectable…
	famille        TEXT NOT NULL DEFAULT '',
	unite          TEXT NOT NULL DEFAULT 'unité',
	prix_vente     INTEGER NOT NULL DEFAULT 0,
	stock_securite INTEGER NOT NULL DEFAULT 0,
	actif          INTEGER NOT NULL DEFAULT 1,
	cree_le        TEXT NOT NULL,
	modifie_le     TEXT NOT NULL
);

-- Livraison reçue d'un fournisseur.
CREATE TABLE livraisons (
	id          INTEGER PRIMARY KEY,
	fournisseur TEXT NOT NULL,
	reference   TEXT NOT NULL DEFAULT '',  -- numéro du bon de livraison
	note        TEXT NOT NULL DEFAULT '',
	recue_le    TEXT NOT NULL,
	recue_par   TEXT NOT NULL
);

-- Un lot est une quantité d'un produit avec un même numéro et une même
-- date de péremption. On délivre toujours le lot qui périme le premier.
CREATE TABLE lots (
	id             INTEGER PRIMARY KEY,
	produit_id     INTEGER NOT NULL REFERENCES produits(id),
	livraison_id   INTEGER REFERENCES livraisons(id),
	numero         TEXT NOT NULL DEFAULT '',
	peremption     TEXT NOT NULL,             -- AAAA-MM-JJ
	quantite_recue INTEGER NOT NULL,
	quantite       INTEGER NOT NULL CHECK (quantite >= 0), -- reste en stock
	prix_achat     INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX lots_produit ON lots(produit_id, peremption);

-- Ordonnance d'une consultation : rédigée pendant la consultation,
-- envoyée à la pharmacie à la clôture.
CREATE TABLE ordonnances (
	id              INTEGER PRIMARY KEY,
	consultation_id INTEGER NOT NULL UNIQUE REFERENCES consultations(id),
	patient_id      INTEGER NOT NULL REFERENCES patients(id),
	medecin_id      INTEGER NOT NULL REFERENCES utilisateurs(id),
	statut          TEXT NOT NULL DEFAULT 'redaction'
		CHECK (statut IN ('redaction', 'a_delivrer', 'delivree', 'partielle', 'non_delivree', 'hors_pharmacie')),
	cree_le         TEXT NOT NULL,
	emise_le        TEXT,
	delivree_le     TEXT,
	delivree_par    TEXT NOT NULL DEFAULT ''
);
CREATE INDEX ordonnances_statut ON ordonnances(statut, emise_le);
CREATE INDEX ordonnances_patient ON ordonnances(patient_id);

-- Ligne d'ordonnance. Sans produit : médicament hors catalogue, que le
-- patient achète ailleurs.
CREATE TABLE lignes_ordonnance (
	id                INTEGER PRIMARY KEY,
	ordonnance_id     INTEGER NOT NULL REFERENCES ordonnances(id),
	produit_id        INTEGER REFERENCES produits(id),
	libelle           TEXT NOT NULL,
	posologie         TEXT NOT NULL DEFAULT '', -- dose et fréquence : « 1 comprimé 3 fois par jour »
	voie              TEXT NOT NULL DEFAULT '',
	duree             TEXT NOT NULL DEFAULT '',
	quantite          INTEGER NOT NULL DEFAULT 0,
	quantite_delivree INTEGER NOT NULL DEFAULT 0,
	prix_unitaire     INTEGER NOT NULL DEFAULT 0, -- figé à la délivrance, pour la caisse
	ordre             INTEGER NOT NULL
);
CREATE INDEX lignes_ordonnance_ordonnance ON lignes_ordonnance(ordonnance_id);

-- Vente au comptoir, à une personne avec ou sans dossier.
CREATE TABLE ventes (
	id         INTEGER PRIMARY KEY,
	client     TEXT NOT NULL DEFAULT '',
	patient_id INTEGER REFERENCES patients(id),
	total      INTEGER NOT NULL,
	statut     TEXT NOT NULL DEFAULT 'a_encaisser' CHECK (statut IN ('a_encaisser', 'payee', 'annulee')),
	vendue_le  TEXT NOT NULL,
	vendue_par TEXT NOT NULL
);
CREATE INDEX ventes_vendue_le ON ventes(vendue_le);

CREATE TABLE lignes_vente (
	id            INTEGER PRIMARY KEY,
	vente_id      INTEGER NOT NULL REFERENCES ventes(id),
	produit_id    INTEGER NOT NULL REFERENCES produits(id),
	quantite      INTEGER NOT NULL CHECK (quantite > 0),
	prix_unitaire INTEGER NOT NULL
);
CREATE INDEX lignes_vente_vente ON lignes_vente(vente_id);

-- Chaque entrée ou sortie de stock, lot par lot. Quantité positive :
-- entrée ; négative : sortie.
CREATE TABLE mouvements_stock (
	id            INTEGER PRIMARY KEY,
	produit_id    INTEGER NOT NULL REFERENCES produits(id),
	lot_id        INTEGER NOT NULL REFERENCES lots(id),
	quantite      INTEGER NOT NULL,
	type          TEXT NOT NULL CHECK (type IN ('livraison', 'delivrance', 'vente', 'ajustement')),
	ordonnance_id INTEGER REFERENCES ordonnances(id),
	vente_id      INTEGER REFERENCES ventes(id),
	motif         TEXT NOT NULL DEFAULT '',
	le            TEXT NOT NULL,
	par           TEXT NOT NULL
);
CREATE INDEX mouvements_stock_produit ON mouvements_stock(produit_id, le);
`,

	// 8 : laboratoire et imagerie (étape 8)
	migrationLaboratoire + catalogueExamensDeDepart(),

	// 9 : facturation et caisse (étape 9)
	migrationCaisse,

	// 10 : import des données existantes (étape 10)
	`
-- Numéro du dossier dans l'ancien registre de la clinique (cahier ou
-- autre logiciel), gardé quand on importe ses patients.
ALTER TABLE patients ADD COLUMN ancien_numero TEXT NOT NULL DEFAULT '';
CREATE INDEX patients_ancien_numero ON patients(ancien_numero) WHERE ancien_numero <> '';
`,

	// 11 : hospitalisation (étape 12)
	migrationHospitalisation,

	// 12 : soins et suivi du séjour (étape 13)
	migrationSoins,
	// 13 : espace patient (étape 14)
	migrationEspacePatient,

	// 14 : accès du directeur à distance, en lecture seule (choix fait
	// sur le serveur de la clinique, recopié sur le serveur en ligne)
	`ALTER TABLE clinique ADD COLUMN acces_distance INTEGER NOT NULL DEFAULT 0;`,

	// 15 : marque du site (TS1, TS2…) placée devant les numéros des
	// nouveaux dossiers, examens et séjours, pour qu'ils ne se mélangent
	// pas entre les sites d'un même groupe
	`ALTER TABLE clinique ADD COLUMN marque_site TEXT NOT NULL DEFAULT '';`,

	// 16 : clinique désactivée par l'administrateur kassMedical+ sur son
	// serveur (plus de connexion, données gardées)
	`ALTER TABLE clinique ADD COLUMN desactivee INTEGER NOT NULL DEFAULT 0;`,

	// 17 : dossiers médicaux reçus des autres sites du même groupe
	// (multi-sites, étape 3). Le serveur en ligne les renvoie ; ils sont
	// gardés tels quels, à part des données du site, et ne repartent pas.
	`
CREATE TABLE partage_sites (
	code    TEXT PRIMARY KEY,
	nom     TEXT NOT NULL,
	marque  TEXT NOT NULL DEFAULT '',
	curseur INTEGER NOT NULL DEFAULT 0,
	recu_le TEXT NOT NULL DEFAULT ''
);
CREATE TABLE partage_lignes (
	site    TEXT NOT NULL,
	tableau TEXT NOT NULL,
	ligne   INTEGER NOT NULL,
	donnees TEXT NOT NULL,
	PRIMARY KEY (site, tableau, ligne)
);
ALTER TABLE synchro_etat ADD COLUMN groupe TEXT NOT NULL DEFAULT '';
`,
	// 18 : modifications d'un même dossier dans plusieurs sites du groupe
	// (multi-sites, étape 4). champs_modifies garde l'heure de la dernière
	// modification de chaque information de l'identité et des antécédents,
	// pour que la plus récente gagne, information par information.
	// fusion_en_cours donne l'heure à noter quand la modification vient
	// d'un autre site (elle garde alors l'heure de ce site).
	`
CREATE TABLE champs_modifies (
	id         INTEGER PRIMARY KEY,
	tableau    TEXT NOT NULL,
	numero     TEXT NOT NULL,
	colonne    TEXT NOT NULL,
	modifie_le TEXT NOT NULL,
	UNIQUE (tableau, numero, colonne)
);
CREATE TABLE fusion_en_cours (horodatage TEXT NOT NULL);
ALTER TABLE partage_lignes ADD COLUMN numero TEXT NOT NULL DEFAULT '';
ALTER TABLE partage_lignes ADD COLUMN recherche TEXT NOT NULL DEFAULT '';
CREATE INDEX partage_lignes_numero ON partage_lignes (tableau, numero);
-- Les dossiers déjà reçus (étape 3) prennent leur numéro et leur texte de recherche.
UPDATE partage_lignes SET
	numero = coalesce((SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'numero'), ''),
	recherche = coalesce((SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'recherche'), '')
	WHERE tableau = 'patients';
CREATE TRIGGER champs_patients_nom AFTER UPDATE OF nom ON patients WHEN OLD.nom IS NOT NEW.nom BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'nom', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_post_nom AFTER UPDATE OF post_nom ON patients WHEN OLD.post_nom IS NOT NEW.post_nom BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'post_nom', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_prenom AFTER UPDATE OF prenom ON patients WHEN OLD.prenom IS NOT NEW.prenom BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'prenom', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_sexe AFTER UPDATE OF sexe ON patients WHEN OLD.sexe IS NOT NEW.sexe BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'sexe', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_date_naissance AFTER UPDATE OF date_naissance ON patients WHEN OLD.date_naissance IS NOT NEW.date_naissance BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'date_naissance', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_lieu_naissance AFTER UPDATE OF lieu_naissance ON patients WHEN OLD.lieu_naissance IS NOT NEW.lieu_naissance BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'lieu_naissance', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_nationalite AFTER UPDATE OF nationalite ON patients WHEN OLD.nationalite IS NOT NEW.nationalite BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'nationalite', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_telephone1 AFTER UPDATE OF telephone1 ON patients WHEN OLD.telephone1 IS NOT NEW.telephone1 BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'telephone1', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_telephone2 AFTER UPDATE OF telephone2 ON patients WHEN OLD.telephone2 IS NOT NEW.telephone2 BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'telephone2', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_telephone3 AFTER UPDATE OF telephone3 ON patients WHEN OLD.telephone3 IS NOT NEW.telephone3 BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'telephone3', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_email AFTER UPDATE OF email ON patients WHEN OLD.email IS NOT NEW.email BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'email', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_profession AFTER UPDATE OF profession ON patients WHEN OLD.profession IS NOT NEW.profession BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'profession', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_etat_civil AFTER UPDATE OF etat_civil ON patients WHEN OLD.etat_civil IS NOT NEW.etat_civil BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'etat_civil', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_ville AFTER UPDATE OF ville ON patients WHEN OLD.ville IS NOT NEW.ville BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'ville', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_commune AFTER UPDATE OF commune ON patients WHEN OLD.commune IS NOT NEW.commune BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'commune', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_adresse AFTER UPDATE OF adresse ON patients WHEN OLD.adresse IS NOT NEW.adresse BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'adresse', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_contact_nom AFTER UPDATE OF contact_nom ON patients WHEN OLD.contact_nom IS NOT NEW.contact_nom BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'contact_nom', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_contact_telephone AFTER UPDATE OF contact_telephone ON patients WHEN OLD.contact_telephone IS NOT NEW.contact_telephone BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'contact_telephone', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_patients_numero_fosa AFTER UPDATE OF numero_fosa ON patients WHEN OLD.numero_fosa IS NOT NEW.numero_fosa BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', NEW.numero, 'numero_fosa', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_dossiers_groupe_sanguin AFTER UPDATE OF groupe_sanguin ON dossiers_medicaux WHEN OLD.groupe_sanguin IS NOT NEW.groupe_sanguin BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
	SELECT 'dossiers_medicaux', numero, 'groupe_sanguin', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) FROM patients WHERE id = NEW.patient_id
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_dossiers_groupe_sanguin_ajout AFTER INSERT ON dossiers_medicaux WHEN NEW.groupe_sanguin <> '' BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
	SELECT 'dossiers_medicaux', numero, 'groupe_sanguin', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) FROM patients WHERE id = NEW.patient_id
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_dossiers_electrophorese AFTER UPDATE OF electrophorese ON dossiers_medicaux WHEN OLD.electrophorese IS NOT NEW.electrophorese BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
	SELECT 'dossiers_medicaux', numero, 'electrophorese', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) FROM patients WHERE id = NEW.patient_id
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_dossiers_electrophorese_ajout AFTER INSERT ON dossiers_medicaux WHEN NEW.electrophorese <> '' BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
	SELECT 'dossiers_medicaux', numero, 'electrophorese', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) FROM patients WHERE id = NEW.patient_id
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_dossiers_medecin_traitant AFTER UPDATE OF medecin_traitant ON dossiers_medicaux WHEN OLD.medecin_traitant IS NOT NEW.medecin_traitant BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
	SELECT 'dossiers_medicaux', numero, 'medecin_traitant', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) FROM patients WHERE id = NEW.patient_id
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_dossiers_medecin_traitant_ajout AFTER INSERT ON dossiers_medicaux WHEN NEW.medecin_traitant <> '' BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
	SELECT 'dossiers_medicaux', numero, 'medecin_traitant', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) FROM patients WHERE id = NEW.patient_id
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_dossiers_antecedents_medicaux AFTER UPDATE OF antecedents_medicaux ON dossiers_medicaux WHEN OLD.antecedents_medicaux IS NOT NEW.antecedents_medicaux BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
	SELECT 'dossiers_medicaux', numero, 'antecedents_medicaux', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) FROM patients WHERE id = NEW.patient_id
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_dossiers_antecedents_medicaux_ajout AFTER INSERT ON dossiers_medicaux WHEN NEW.antecedents_medicaux <> '' BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
	SELECT 'dossiers_medicaux', numero, 'antecedents_medicaux', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) FROM patients WHERE id = NEW.patient_id
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_dossiers_antecedents_chirurgicaux AFTER UPDATE OF antecedents_chirurgicaux ON dossiers_medicaux WHEN OLD.antecedents_chirurgicaux IS NOT NEW.antecedents_chirurgicaux BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
	SELECT 'dossiers_medicaux', numero, 'antecedents_chirurgicaux', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) FROM patients WHERE id = NEW.patient_id
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_dossiers_antecedents_chirurgicaux_ajout AFTER INSERT ON dossiers_medicaux WHEN NEW.antecedents_chirurgicaux <> '' BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
	SELECT 'dossiers_medicaux', numero, 'antecedents_chirurgicaux', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) FROM patients WHERE id = NEW.patient_id
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_dossiers_antecedents_familiaux AFTER UPDATE OF antecedents_familiaux ON dossiers_medicaux WHEN OLD.antecedents_familiaux IS NOT NEW.antecedents_familiaux BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
	SELECT 'dossiers_medicaux', numero, 'antecedents_familiaux', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) FROM patients WHERE id = NEW.patient_id
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_dossiers_antecedents_familiaux_ajout AFTER INSERT ON dossiers_medicaux WHEN NEW.antecedents_familiaux <> '' BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
	SELECT 'dossiers_medicaux', numero, 'antecedents_familiaux', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) FROM patients WHERE id = NEW.patient_id
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_dossiers_antecedents_gyneco AFTER UPDATE OF antecedents_gyneco ON dossiers_medicaux WHEN OLD.antecedents_gyneco IS NOT NEW.antecedents_gyneco BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
	SELECT 'dossiers_medicaux', numero, 'antecedents_gyneco', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) FROM patients WHERE id = NEW.patient_id
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_dossiers_antecedents_gyneco_ajout AFTER INSERT ON dossiers_medicaux WHEN NEW.antecedents_gyneco <> '' BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
	SELECT 'dossiers_medicaux', numero, 'antecedents_gyneco', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) FROM patients WHERE id = NEW.patient_id
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_dossiers_mode_de_vie AFTER UPDATE OF mode_de_vie ON dossiers_medicaux WHEN OLD.mode_de_vie IS NOT NEW.mode_de_vie BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
	SELECT 'dossiers_medicaux', numero, 'mode_de_vie', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) FROM patients WHERE id = NEW.patient_id
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
CREATE TRIGGER champs_dossiers_mode_de_vie_ajout AFTER INSERT ON dossiers_medicaux WHEN NEW.mode_de_vie <> '' BEGIN
	INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
	SELECT 'dossiers_medicaux', numero, 'mode_de_vie', coalesce((SELECT horodatage FROM fusion_en_cours LIMIT 1), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) FROM patients WHERE id = NEW.patient_id
	ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le;
END;
`,
	// 19 : chaque ligne reçue d'un autre site garde le numéro de la ligne
	// dont elle dépend (le patient d'une consultation, la consultation d'un
	// diagnostic…), pour afficher vite le dossier vu du groupe (étape 5).
	`
ALTER TABLE partage_lignes ADD COLUMN parent INTEGER;
CREATE INDEX partage_lignes_parent ON partage_lignes (site, tableau, parent);
UPDATE partage_lignes SET parent = (SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'patient_id') WHERE tableau = 'allergies';
UPDATE partage_lignes SET parent = (SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'patient_id') WHERE tableau = 'constantes';
UPDATE partage_lignes SET parent = (SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'patient_id') WHERE tableau = 'consultations';
UPDATE partage_lignes SET parent = (SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'patient_id') WHERE tableau = 'ordonnances';
UPDATE partage_lignes SET parent = (SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'patient_id') WHERE tableau = 'demandes_examens';
UPDATE partage_lignes SET parent = (SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'patient_id') WHERE tableau = 'sejours';
UPDATE partage_lignes SET parent = (SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'patient_id') WHERE tableau = 'documents';
UPDATE partage_lignes SET parent = (SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'patient_id') WHERE tableau = 'prises_en_charge';
UPDATE partage_lignes SET parent = (SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'consultation_id') WHERE tableau = 'diagnostics';
UPDATE partage_lignes SET parent = (SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'consultation_id') WHERE tableau = 'avis';
UPDATE partage_lignes SET parent = (SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'ordonnance_id') WHERE tableau = 'lignes_ordonnance';
UPDATE partage_lignes SET parent = (SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'demande_id') WHERE tableau = 'analyses';
UPDATE partage_lignes SET parent = (SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'analyse_id') WHERE tableau = 'resultats';
UPDATE partage_lignes SET parent = (SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'sejour_id') WHERE tableau = 'comptes_rendus_operatoires';
UPDATE partage_lignes SET parent = (SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'sejour_id') WHERE tableau = 'prescriptions_sejour';
UPDATE partage_lignes SET parent = (SELECT json_extract(donnees, '$.v[' || c.key || ']') FROM json_each(donnees, '$.c') c WHERE c.value = 'sejour_id') WHERE tableau = 'observations_sejour';
`,
	// 20 : chiffres des autres sites du groupe (totaux du mois, sans aucun
	// nom de patient) pour les statistiques du directeur (étape 6), et
	// date de la dernière copie reçue de chacun par le serveur en ligne.
	`
ALTER TABLE partage_sites ADD COLUMN chiffres TEXT NOT NULL DEFAULT '';
ALTER TABLE partage_sites ADD COLUMN copie_du TEXT NOT NULL DEFAULT '';
`,
	// 21 : un seul compte par personne pour tout le groupe (étape 7).
	// compte_groupe relie un compte ouvert ici à celui d'un autre site
	// (« site:numéro » du compte d'origine) ; mdp_modifie_le dit quel site
	// a changé le mot de passe le plus récemment.
	`
ALTER TABLE utilisateurs ADD COLUMN compte_groupe TEXT NOT NULL DEFAULT '';
ALTER TABLE utilisateurs ADD COLUMN mdp_modifie_le TEXT NOT NULL DEFAULT '';
`,
	// 22 : paiement mobile (V2, étape 1). Le compte marchand de la clinique
	// chez le prestataire, et les paiements demandés aux téléphones des
	// patients.
	migrationPaiementMobile,
	// 23 : Mobile Money à la caisse (V2, étape 2).
	migrationMobileCaisse,
	// 24 : paiement depuis l'espace patient (V2, étape 3).
	migrationPaiementPatient,
	// 25 : abonnement payé en ligne (V2, étape 4) : ce que le serveur en
	// ligne dit de l'abonnement (JSON : prix, devise, dernier jour payé…).
	`ALTER TABLE synchro_etat ADD COLUMN abonnement TEXT NOT NULL DEFAULT '';`,
	// 26 : reprise des données d'un autre logiciel (MedicoSoft). Chaque
	// ligne reprise est notée avec son identifiant d'origine : importer
	// une nouvelle sauvegarde n'ajoute que ce qui est nouveau.
	`
CREATE TABLE reprises (
	logiciel TEXT NOT NULL,   -- « medicosoft »
	tableau  TEXT NOT NULL,   -- table d'origine (patient, consultation…)
	ancien   TEXT NOT NULL,   -- identifiant dans l'ancien logiciel
	nouvel   INTEGER NOT NULL, -- ligne créée ici (0 : rien de repris)
	PRIMARY KEY (logiciel, tableau, ancien)
);
`,
	// 27 : téléconsultation (V2, étapes 5 à 8). Un rendez-vous peut se
	// faire à distance, par appel vidéo ; son prix est alors figé à la
	// prise du rendez-vous, pour être payé avant l'appel.
	`
ALTER TABLE rendez_vous ADD COLUMN teleconsultation INTEGER NOT NULL DEFAULT 0;
ALTER TABLE rendez_vous ADD COLUMN prix INTEGER NOT NULL DEFAULT 0;

-- Une ligne de facture peut venir d'une téléconsultation (facturée avec
-- son rendez-vous). Comme pour les séjours, on recrée la table en
-- gardant les mêmes identifiants.
CREATE TABLE lignes_facture_nouvelle (
	id            INTEGER PRIMARY KEY,
	facture_id    INTEGER NOT NULL REFERENCES factures(id),
	source        TEXT NOT NULL CHECK (source IN ('consultation', 'examen', 'ordonnance', 'vente', 'acte', 'sejour', 'teleconsultation')),
	source_id     INTEGER,
	code          TEXT NOT NULL DEFAULT '',
	libelle       TEXT NOT NULL,
	quantite      INTEGER NOT NULL DEFAULT 1,
	prix_unitaire INTEGER NOT NULL,
	ordre         INTEGER NOT NULL
);
INSERT INTO lignes_facture_nouvelle (id, facture_id, source, source_id, code, libelle, quantite, prix_unitaire, ordre)
	SELECT id, facture_id, source, source_id, code, libelle, quantite, prix_unitaire, ordre FROM lignes_facture;
DROP TABLE lignes_facture;
ALTER TABLE lignes_facture_nouvelle RENAME TO lignes_facture;
CREATE INDEX lignes_facture_facture ON lignes_facture(facture_id);
CREATE INDEX lignes_facture_source ON lignes_facture(source, source_id);
`,
	// 28 : les médecins peuvent faire leurs téléconsultations depuis chez
	// eux, sur le serveur en ligne (choix du directeur).
	`ALTER TABLE clinique ADD COLUMN medecins_distance INTEGER NOT NULL DEFAULT 0;`,

	// 29 : l'« autre numéro » du patient (ancien « numéro FOSA ») se
	// retrouve dans la recherche. Les numéros sont surtout des chiffres et
	// des lettres sans accent : lower() suffit.
	`UPDATE patients SET recherche = recherche || ' ' || lower(trim(numero_fosa))
		WHERE trim(numero_fosa) <> '' AND instr(recherche, lower(trim(numero_fosa))) = 0;`,
}

const migrationPaiementMobile = `
-- Le compte de la clinique chez le prestataire de paiement. Le jeton
-- d'accès est un secret : cette table reste sur le serveur de la clinique
-- et n'est jamais recopiée sur le serveur en ligne.
CREATE TABLE paiement_compte (
	id          INTEGER PRIMARY KEY CHECK (id = 1),
	prestataire TEXT NOT NULL,
	mode        TEXT NOT NULL CHECK (mode IN ('essai', 'reel')),
	jeton       TEXT NOT NULL,
	entreprise  TEXT NOT NULL DEFAULT '',
	operateurs  TEXT NOT NULL DEFAULT '[]', -- JSON : opérateurs ouverts dans le pays
	verifie_le  TEXT NOT NULL,
	modifie_le  TEXT NOT NULL,
	modifie_par TEXT NOT NULL
);

-- Chaque demande de paiement envoyée au téléphone d'un patient.
-- reference est l'identifiant donné au prestataire : renvoyer la même
-- demande ne fait jamais payer deux fois.
CREATE TABLE paiements_mobiles (
	id            INTEGER PRIMARY KEY,
	reference     TEXT NOT NULL UNIQUE,
	objet         TEXT NOT NULL CHECK (objet IN ('essai')),
	mode          TEXT NOT NULL,
	montant       INTEGER NOT NULL CHECK (montant > 0),
	monnaie       TEXT NOT NULL,
	telephone     TEXT NOT NULL,
	operateur     TEXT NOT NULL,
	statut        TEXT NOT NULL CHECK (statut IN ('en_attente', 'paye', 'echoue', 'a_verifier')),
	motif         TEXT NOT NULL DEFAULT '',
	ref_operateur TEXT NOT NULL DEFAULT '',
	cree_le       TEXT NOT NULL,
	cree_par      TEXT NOT NULL,
	termine_le    TEXT
);
CREATE INDEX paiements_mobiles_cree ON paiements_mobiles(cree_le);
`

const migrationMobileCaisse = `
-- Une demande de paiement peut maintenant régler une facture. Le reçu
-- R26- (paiement_id) est fait une seule fois, quand le prestataire
-- confirme. valeur est le montant porté sur la facture, en monnaie
-- principale (taux du jour au moment de la demande).
CREATE TABLE paiements_mobiles_nouvelle (
	id            INTEGER PRIMARY KEY,
	reference     TEXT NOT NULL UNIQUE,
	objet         TEXT NOT NULL CHECK (objet IN ('essai', 'facture')),
	mode          TEXT NOT NULL,
	montant       INTEGER NOT NULL CHECK (montant > 0),
	monnaie       TEXT NOT NULL,
	telephone     TEXT NOT NULL,
	operateur     TEXT NOT NULL,
	statut        TEXT NOT NULL CHECK (statut IN ('en_attente', 'paye', 'echoue', 'a_verifier')),
	motif         TEXT NOT NULL DEFAULT '',
	ref_operateur TEXT NOT NULL DEFAULT '',
	cree_le       TEXT NOT NULL,
	cree_par      TEXT NOT NULL,
	termine_le    TEXT,
	facture_id    INTEGER REFERENCES factures(id),
	caissier_id   INTEGER REFERENCES utilisateurs(id),
	valeur        INTEGER NOT NULL DEFAULT 0,
	taux          REAL NOT NULL DEFAULT 1,
	paiement_id   INTEGER REFERENCES paiements(id)
);
INSERT INTO paiements_mobiles_nouvelle (id, reference, objet, mode, montant, monnaie, telephone, operateur, statut, motif,
	ref_operateur, cree_le, cree_par, termine_le)
	SELECT id, reference, objet, mode, montant, monnaie, telephone, operateur, statut, motif, ref_operateur, cree_le, cree_par,
		termine_le FROM paiements_mobiles;
DROP TABLE paiements_mobiles;
ALTER TABLE paiements_mobiles_nouvelle RENAME TO paiements_mobiles;
CREATE INDEX paiements_mobiles_cree ON paiements_mobiles(cree_le);
CREATE INDEX paiements_mobiles_statut ON paiements_mobiles(statut);
-- Une seule demande en attente à la fois par facture.
CREATE UNIQUE INDEX paiements_mobiles_facture_en_attente ON paiements_mobiles(facture_id)
	WHERE statut = 'en_attente' AND facture_id IS NOT NULL;

-- Les reçus peuvent venir du Mobile Money. SQLite ne sait pas changer
-- une contrainte CHECK : on recrée la table en gardant les identifiants.
CREATE TABLE paiements_nouvelle (
	id          INTEGER PRIMARY KEY,
	facture_id  INTEGER NOT NULL REFERENCES factures(id),
	numero      TEXT NOT NULL UNIQUE,
	montant     INTEGER NOT NULL,
	mode        TEXT NOT NULL CHECK (mode IN ('especes', 'carte', 'mobile')),
	monnaie     TEXT NOT NULL,
	recu        INTEGER NOT NULL,
	taux        REAL NOT NULL DEFAULT 1,
	rendu       INTEGER NOT NULL DEFAULT 0,
	motif       TEXT NOT NULL DEFAULT '',
	le          TEXT NOT NULL,
	caissier_id INTEGER NOT NULL REFERENCES utilisateurs(id),
	par         TEXT NOT NULL,
	cloture_id  INTEGER REFERENCES clotures(id)
);
INSERT INTO paiements_nouvelle SELECT id, facture_id, numero, montant, mode, monnaie, recu, taux, rendu, motif, le,
	caissier_id, par, cloture_id FROM paiements;
DROP TABLE paiements;
ALTER TABLE paiements_nouvelle RENAME TO paiements;
CREATE INDEX paiements_facture ON paiements(facture_id);
CREATE INDEX paiements_caissier ON paiements(caissier_id, cloture_id);
CREATE INDEX paiements_le ON paiements(le);

-- La clôture compte à part ce qui est arrivé par Mobile Money.
ALTER TABLE clotures ADD COLUMN mobile INTEGER NOT NULL DEFAULT 0;
`

const migrationPaiementPatient = `
-- Le directeur choisit si les patients peuvent payer leurs factures par
-- Mobile Money depuis leur espace patient. Le réglage est recopié sur le
-- serveur en ligne, qui affiche alors le bouton « Payer ».
ALTER TABLE clinique ADD COLUMN paiement_patients INTEGER NOT NULL DEFAULT 0;

-- Un reçu payé par le patient depuis son espace n'a pas de caissier : il
-- n'entre dans la clôture d'aucune caisse.
CREATE TABLE paiements_nouvelle (
	id          INTEGER PRIMARY KEY,
	facture_id  INTEGER NOT NULL REFERENCES factures(id),
	numero      TEXT NOT NULL UNIQUE,
	montant     INTEGER NOT NULL,
	mode        TEXT NOT NULL CHECK (mode IN ('especes', 'carte', 'mobile')),
	monnaie     TEXT NOT NULL,
	recu        INTEGER NOT NULL,
	taux        REAL NOT NULL DEFAULT 1,
	rendu       INTEGER NOT NULL DEFAULT 0,
	motif       TEXT NOT NULL DEFAULT '',
	le          TEXT NOT NULL,
	caissier_id INTEGER REFERENCES utilisateurs(id),
	par         TEXT NOT NULL,
	cloture_id  INTEGER REFERENCES clotures(id)
);
INSERT INTO paiements_nouvelle SELECT id, facture_id, numero, montant, mode, monnaie, recu, taux, rendu, motif, le,
	caissier_id, par, cloture_id FROM paiements;
DROP TABLE paiements;
ALTER TABLE paiements_nouvelle RENAME TO paiements;
CREATE INDEX paiements_facture ON paiements(facture_id);
CREATE INDEX paiements_caissier ON paiements(caissier_id, cloture_id);
CREATE INDEX paiements_le ON paiements(le);

-- Sur le serveur en ligne seulement : les demandes de paiement faites
-- depuis l'espace patient en ligne. Le serveur de la clinique vient les
-- chercher, les envoie lui-même au prestataire (il est seul à avoir le
-- jeton) et redit où elles en sont. Cette table n'est jamais recopiée.
CREATE TABLE demandes_en_ligne (
	reference  TEXT PRIMARY KEY,           -- donnée ensuite au prestataire
	patient_id INTEGER NOT NULL,
	facture_id INTEGER NOT NULL,
	telephone  TEXT NOT NULL,
	montant    INTEGER NOT NULL CHECK (montant > 0),
	monnaie    TEXT NOT NULL,
	statut     TEXT NOT NULL CHECK (statut IN ('nouvelle', 'en_attente', 'paye', 'echoue', 'a_verifier', 'refusee')),
	motif      TEXT NOT NULL DEFAULT '',
	operateur  TEXT NOT NULL DEFAULT '',
	cree_le    TEXT NOT NULL,
	modifie_le TEXT NOT NULL
);
CREATE INDEX demandes_en_ligne_statut ON demandes_en_ligne(statut, cree_le);
CREATE INDEX demandes_en_ligne_patient ON demandes_en_ligne(patient_id, cree_le);
`

const migrationLaboratoire = `
-- Catalogue des examens de la clinique, que le laboratoire tient à jour.
CREATE TABLE examens (
	id      INTEGER PRIMARY KEY,
	type    TEXT NOT NULL CHECK (type IN ('labo', 'imagerie')),
	code    TEXT NOT NULL,
	libelle TEXT NOT NULL,
	famille TEXT NOT NULL DEFAULT '',
	prix    INTEGER NOT NULL DEFAULT 0,
	actif   INTEGER NOT NULL DEFAULT 1,
	UNIQUE (type, code)
);

-- Ce que l'on mesure pour un examen (« Hémoglobine », en g/dL, normale
-- entre 12 et 16), ou les réponses possibles (« Négatif|Positif »).
CREATE TABLE parametres_examen (
	id        INTEGER PRIMARY KEY,
	examen_id INTEGER NOT NULL REFERENCES examens(id),
	nom       TEXT NOT NULL,
	unite     TEXT NOT NULL DEFAULT '',
	min       REAL,                       -- valeurs normales ; vide : pas de borne
	max       REAL,
	choix     TEXT NOT NULL DEFAULT '',   -- réponses séparées par « | » ; vide : saisie libre
	normal    TEXT NOT NULL DEFAULT '',   -- la réponse normale parmi les choix
	ordre     INTEGER NOT NULL
);
CREATE INDEX parametres_examen_examen ON parametres_examen(examen_id, ordre);

-- Prise en charge d'un examen demandé. Les examens d'une même
-- consultation partagent un numéro (« L26-0042 ») : un seul prélèvement.
CREATE TABLE analyses (
	id          INTEGER PRIMARY KEY,
	demande_id  INTEGER NOT NULL UNIQUE REFERENCES demandes_examens(id),
	examen_id   INTEGER REFERENCES examens(id),
	numero      TEXT NOT NULL,
	prix        INTEGER NOT NULL DEFAULT 0, -- figé à la prise en charge, pour la caisse
	etat        TEXT NOT NULL DEFAULT 'en_cours' CHECK (etat IN ('en_cours', 'a_valider', 'valide')),
	pris_le     TEXT NOT NULL,
	pris_par    TEXT NOT NULL,
	saisi_le    TEXT,
	saisi_par   TEXT NOT NULL DEFAULT '',
	valide_le   TEXT,
	valide_par  TEXT NOT NULL DEFAULT '',
	commentaire TEXT NOT NULL DEFAULT '' -- conclusion, ou compte rendu d'imagerie
);
CREATE INDEX analyses_numero ON analyses(numero);
CREATE INDEX analyses_etat ON analyses(etat, valide_le);

-- Résultats d'une analyse, recopiés avec leur unité et leurs valeurs
-- normales : changer le catalogue ne change pas un résultat rendu.
CREATE TABLE resultats (
	id         INTEGER PRIMARY KEY,
	analyse_id INTEGER NOT NULL REFERENCES analyses(id),
	parametre  TEXT NOT NULL,
	valeur     TEXT NOT NULL,
	unite      TEXT NOT NULL DEFAULT '',
	normale    TEXT NOT NULL DEFAULT '',  -- « 12 – 16 », « Négatif »
	anormal    TEXT NOT NULL DEFAULT '' CHECK (anormal IN ('', 'bas', 'haut', 'anormal')),
	ordre      INTEGER NOT NULL
);
CREATE INDEX resultats_analyse ON resultats(analyse_id, ordre);

-- Images d'un examen d'imagerie : ce sont des documents du dossier.
ALTER TABLE documents ADD COLUMN analyse_id INTEGER REFERENCES analyses(id);
CREATE INDEX documents_analyse ON documents(analyse_id);
`

const migrationCaisse = `
-- Remise que le caissier peut accorder seul, en pourcentage de la
-- facture ; au-delà, il faut le directeur. caisse_depuis : début de la
-- caisse dans kassMedical+ ; ce qui a été fait avant a été payé ailleurs.
ALTER TABLE clinique ADD COLUMN remise_max INTEGER NOT NULL DEFAULT 10;
ALTER TABLE clinique ADD COLUMN caisse_depuis TEXT NOT NULL DEFAULT '';
UPDATE clinique SET caisse_depuis = strftime('%Y-%m-%dT%H:%M:%SZ', 'now');

-- Actes que la caisse ajoute à la main (pansement, injection, suture…).
CREATE TABLE actes (
	id      INTEGER PRIMARY KEY,
	code    TEXT NOT NULL DEFAULT '',
	nom     TEXT NOT NULL UNIQUE COLLATE NOCASE,
	prix    INTEGER NOT NULL DEFAULT 0 CHECK (prix >= 0),
	actif   INTEGER NOT NULL DEFAULT 1,
	cree_le TEXT NOT NULL
);

-- Facture d'un patient (ou d'un client de la pharmacie sans dossier).
-- Une pro forma (devis) a son propre numéro et n'est jamais encaissée.
-- Les montants sont en monnaie principale, sans décimales.
CREATE TABLE factures (
	id               INTEGER PRIMARY KEY,
	numero           TEXT NOT NULL UNIQUE,         -- F26-0001 ; pro forma P26-0001
	patient_id       INTEGER REFERENCES patients(id),
	client           TEXT NOT NULL DEFAULT '',
	organisme_id     INTEGER REFERENCES organismes(id),
	matricule        TEXT NOT NULL DEFAULT '',
	taux             INTEGER NOT NULL DEFAULT 0,   -- part de l'organisme, figée (%)
	total            INTEGER NOT NULL,             -- somme des lignes
	remise           INTEGER NOT NULL DEFAULT 0,
	motif_remise     TEXT NOT NULL DEFAULT '',
	part_organisme   INTEGER NOT NULL DEFAULT 0,
	part_patient     INTEGER NOT NULL,
	paye             INTEGER NOT NULL DEFAULT 0,   -- déjà payé par le patient
	statut           TEXT NOT NULL
		CHECK (statut IN ('pro_forma', 'a_payer', 'partielle', 'payee', 'annulee')),
	echeance         TEXT NOT NULL DEFAULT '',     -- date prévue pour le reste
	cree_le          TEXT NOT NULL,
	cree_par         TEXT NOT NULL,
	annulee_le       TEXT,
	annulee_par      TEXT NOT NULL DEFAULT '',
	motif_annulation TEXT NOT NULL DEFAULT ''
);
CREATE INDEX factures_patient ON factures(patient_id);
CREATE INDEX factures_cree_le ON factures(cree_le);
CREATE INDEX factures_statut ON factures(statut);
CREATE INDEX factures_organisme ON factures(organisme_id, cree_le);

-- Ligne de facture. source dit d'où elle vient : un passage
-- (consultation), une demande d'examen, une ordonnance délivrée, une
-- vente au comptoir, ou un acte ajouté à la main (sans source_id).
CREATE TABLE lignes_facture (
	id            INTEGER PRIMARY KEY,
	facture_id    INTEGER NOT NULL REFERENCES factures(id),
	source        TEXT NOT NULL CHECK (source IN ('consultation', 'examen', 'ordonnance', 'vente', 'acte')),
	source_id     INTEGER,
	code          TEXT NOT NULL DEFAULT '',
	libelle       TEXT NOT NULL,
	quantite      INTEGER NOT NULL DEFAULT 1,
	prix_unitaire INTEGER NOT NULL,
	ordre         INTEGER NOT NULL
);
CREATE INDEX lignes_facture_facture ON lignes_facture(facture_id);
CREATE INDEX lignes_facture_source ON lignes_facture(source, source_id);

-- Clôture de caisse : un caissier compte son tiroir et arrête ses
-- encaissements. Les montants en monnaie secondaire sont en centimes.
CREATE TABLE clotures (
	id                 INTEGER PRIMARY KEY,
	caissier_id        INTEGER NOT NULL REFERENCES utilisateurs(id),
	caissier           TEXT NOT NULL,
	depuis             TEXT NOT NULL,              -- premier encaissement compté
	le                 TEXT NOT NULL,
	nombre             INTEGER NOT NULL,           -- encaissements
	especes            INTEGER NOT NULL,           -- attendu en monnaie principale
	devise             INTEGER NOT NULL DEFAULT 0, -- attendu en monnaie secondaire (centimes)
	carte              INTEGER NOT NULL DEFAULT 0,
	remboursements     INTEGER NOT NULL DEFAULT 0,
	especes_comptees   INTEGER NOT NULL,
	devise_comptee     INTEGER NOT NULL DEFAULT 0,
	note               TEXT NOT NULL DEFAULT ''
);
CREATE INDEX clotures_caissier ON clotures(caissier_id, le);

-- Encaissement (ou remboursement, montant négatif) sur une facture. Le
-- reçu porte son numéro. recu : ce que le patient a donné, dans la
-- monnaie choisie, en centimes ; rendu : la monnaie rendue (principale).
CREATE TABLE paiements (
	id          INTEGER PRIMARY KEY,
	facture_id  INTEGER NOT NULL REFERENCES factures(id),
	numero      TEXT NOT NULL UNIQUE,              -- R26-0001
	montant     INTEGER NOT NULL,                  -- porté sur la facture
	mode        TEXT NOT NULL CHECK (mode IN ('especes', 'carte')),
	monnaie     TEXT NOT NULL,
	recu        INTEGER NOT NULL,
	taux        REAL NOT NULL DEFAULT 1,
	rendu       INTEGER NOT NULL DEFAULT 0,
	motif       TEXT NOT NULL DEFAULT '',          -- remboursement
	le          TEXT NOT NULL,
	caissier_id INTEGER NOT NULL REFERENCES utilisateurs(id),
	par         TEXT NOT NULL,
	cloture_id  INTEGER REFERENCES clotures(id)
);
CREATE INDEX paiements_facture ON paiements(facture_id);
CREATE INDEX paiements_caissier ON paiements(caissier_id, cloture_id);
CREATE INDEX paiements_le ON paiements(le);

-- Taux de change du jour : 1 unité de monnaie secondaire (le dollar)
-- vaut taux unités de monnaie principale (francs congolais).
CREATE TABLE taux_change (
	id       INTEGER PRIMARY KEY,
	jour     TEXT NOT NULL UNIQUE,                 -- AAAA-MM-JJ
	monnaie  TEXT NOT NULL,
	taux     REAL NOT NULL CHECK (taux > 0),
	saisi_le TEXT NOT NULL,
	saisi_par TEXT NOT NULL
);
`

const migrationHospitalisation = `
-- Lits de la clinique, paramétrés par le directeur. statut dit ce qu'on
-- voit sur la carte des lits ; un lit désactivé (actif = 0) est hors
-- service. prix_jour : prix d'une journée, pour la facture du séjour.
CREATE TABLE lits (
	id         INTEGER PRIMARY KEY,
	nom        TEXT NOT NULL UNIQUE COLLATE NOCASE,
	chambre    TEXT NOT NULL DEFAULT '',
	service_id INTEGER NOT NULL REFERENCES services(id),
	prix_jour  INTEGER NOT NULL DEFAULT 0 CHECK (prix_jour >= 0),
	statut     TEXT NOT NULL DEFAULT 'libre' CHECK (statut IN ('libre', 'occupe', 'nettoyage', 'reserve')),
	note       TEXT NOT NULL DEFAULT '',  -- pour qui le lit est réservé
	statut_le  TEXT NOT NULL,
	actif      INTEGER NOT NULL DEFAULT 1,
	cree_le    TEXT NOT NULL
);

-- Séjour d'un patient hospitalisé, de l'admission à la sortie. lit_id et
-- service_id sont ceux d'aujourd'hui ; le parcours est dans mouvements_lits.
CREATE TABLE sejours (
	id          INTEGER PRIMARY KEY,
	numero      TEXT NOT NULL UNIQUE,     -- H26-0001
	patient_id  INTEGER NOT NULL REFERENCES patients(id),
	lit_id      INTEGER NOT NULL REFERENCES lits(id),
	service_id  INTEGER NOT NULL REFERENCES services(id),
	medecin_id  INTEGER NOT NULL REFERENCES utilisateurs(id),
	motif       TEXT NOT NULL DEFAULT '',
	statut      TEXT NOT NULL DEFAULT 'en_cours' CHECK (statut IN ('en_cours', 'sorti')),
	admis_le    TEXT NOT NULL,
	admis_par   TEXT NOT NULL,
	sorti_le    TEXT,
	sorti_par   TEXT NOT NULL DEFAULT '',
	mode_sortie TEXT NOT NULL DEFAULT ''
		CHECK (mode_sortie IN ('', 'gueri', 'ameliore', 'transfere', 'contre_avis', 'evade', 'decede')),
	note_sortie TEXT NOT NULL DEFAULT ''
);
-- Un patient n'a qu'un séjour en cours, un lit n'a qu'un patient.
CREATE UNIQUE INDEX sejours_patient_en_cours ON sejours(patient_id) WHERE statut = 'en_cours';
CREATE UNIQUE INDEX sejours_lit_en_cours ON sejours(lit_id) WHERE statut = 'en_cours';
CREATE INDEX sejours_sorti_le ON sejours(sorti_le);

-- Parcours du patient pendant son séjour : une ligne par lit occupé.
-- fin vide : le patient y est encore.
CREATE TABLE mouvements_lits (
	id         INTEGER PRIMARY KEY,
	sejour_id  INTEGER NOT NULL REFERENCES sejours(id),
	lit_id     INTEGER NOT NULL REFERENCES lits(id),
	service_id INTEGER NOT NULL REFERENCES services(id),
	debut      TEXT NOT NULL,
	fin        TEXT,
	motif      TEXT NOT NULL DEFAULT '',  -- motif du transfert
	par        TEXT NOT NULL
);
CREATE INDEX mouvements_lits_sejour ON mouvements_lits(sejour_id, debut);
`

const migrationSoins = `
-- Prix d'une journée dans ce lit, figé à l'entrée dans le lit : la
-- facture du séjour ne change pas si le directeur modifie le tarif.
ALTER TABLE mouvements_lits ADD COLUMN prix_jour INTEGER NOT NULL DEFAULT 0;
UPDATE mouvements_lits SET prix_jour = (SELECT prix_jour FROM lits WHERE lits.id = mouvements_lits.lit_id);

-- Traitement prescrit par le médecin pendant le séjour : une ligne par
-- médicament, donné aux heures de horaires (« 08:00,14:00,20:00 »), du
-- jour debut au jour fin inclus (fin vide : jusqu'à l'arrêt).
CREATE TABLE prescriptions_sejour (
	id            INTEGER PRIMARY KEY,
	sejour_id     INTEGER NOT NULL REFERENCES sejours(id),
	produit_id    INTEGER REFERENCES produits(id),
	medicament    TEXT NOT NULL,
	dose          TEXT NOT NULL,
	voie          TEXT NOT NULL DEFAULT '',
	horaires      TEXT NOT NULL,
	debut         TEXT NOT NULL,   -- AAAA-MM-JJ
	fin           TEXT,            -- AAAA-MM-JJ
	consignes     TEXT NOT NULL DEFAULT '',
	prescrit_le   TEXT NOT NULL,
	prescrit_par  TEXT NOT NULL,
	arretee_le    TEXT,
	arretee_par   TEXT NOT NULL DEFAULT ''
);
CREATE INDEX prescriptions_sejour_sejour ON prescriptions_sejour(sejour_id);

-- Chaque prise prévue notée par un soignant. Une prise « reportée » peut
-- ensuite être donnée ou refusée ; les autres sont définitives.
CREATE TABLE administrations (
	id              INTEGER PRIMARY KEY,
	prescription_id INTEGER NOT NULL REFERENCES prescriptions_sejour(id),
	jour            TEXT NOT NULL,   -- AAAA-MM-JJ
	heure           TEXT NOT NULL,   -- HH:MM
	statut          TEXT NOT NULL CHECK (statut IN ('administre', 'refuse', 'reporte')),
	note            TEXT NOT NULL DEFAULT '',
	le              TEXT NOT NULL,
	par             TEXT NOT NULL,
	UNIQUE (prescription_id, jour, heure)
);

-- Dossier de soins : observations datées, soins réalisés et, si elles
-- ont été prises en même temps, les constantes (table constantes).
CREATE TABLE observations_sejour (
	id            INTEGER PRIMARY KEY,
	sejour_id     INTEGER NOT NULL REFERENCES sejours(id),
	le            TEXT NOT NULL,
	observation   TEXT NOT NULL DEFAULT '',
	soins         TEXT NOT NULL DEFAULT '',
	constantes_id INTEGER REFERENCES constantes(id),
	par           TEXT NOT NULL,
	role          TEXT NOT NULL
);
CREATE INDEX observations_sejour_sejour ON observations_sejour(sejour_id, le);

-- Compte rendu opératoire, rédigé par le chirurgien dans le séjour.
CREATE TABLE comptes_rendus_operatoires (
	id              INTEGER PRIMARY KEY,
	sejour_id       INTEGER NOT NULL REFERENCES sejours(id),
	date_operation  TEXT NOT NULL,   -- AAAA-MM-JJ
	heure_debut     TEXT NOT NULL DEFAULT '',
	heure_fin       TEXT NOT NULL DEFAULT '',
	chirurgien_id   INTEGER NOT NULL REFERENCES utilisateurs(id),
	aides           TEXT NOT NULL DEFAULT '',
	anesthesiste    TEXT NOT NULL DEFAULT '',
	instrumentiste  TEXT NOT NULL DEFAULT '',
	indication      TEXT NOT NULL,
	acte            TEXT NOT NULL,
	anesthesie      TEXT NOT NULL,
	deroulement     TEXT NOT NULL,
	suites          TEXT NOT NULL DEFAULT '',
	cree_le         TEXT NOT NULL,
	cree_par        TEXT NOT NULL,
	modifie_le      TEXT,
	modifie_par     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX comptes_rendus_operatoires_sejour ON comptes_rendus_operatoires(sejour_id);

-- Modèles de compte rendu, enregistrés par les médecins pour les
-- interventions courantes (césarienne, appendicectomie…).
CREATE TABLE modeles_operatoires (
	id          INTEGER PRIMARY KEY,
	nom         TEXT NOT NULL UNIQUE COLLATE NOCASE,
	indication  TEXT NOT NULL DEFAULT '',
	acte        TEXT NOT NULL DEFAULT '',
	anesthesie  TEXT NOT NULL DEFAULT '',
	deroulement TEXT NOT NULL DEFAULT '',
	suites      TEXT NOT NULL DEFAULT '',
	modifie_le  TEXT NOT NULL,
	modifie_par TEXT NOT NULL
);

-- Les lignes de facture peuvent venir d'un séjour (frais
-- d'hospitalisation). SQLite ne sait pas changer une contrainte CHECK :
-- on recrée la table en gardant les mêmes identifiants.
CREATE TABLE lignes_facture_nouvelle (
	id            INTEGER PRIMARY KEY,
	facture_id    INTEGER NOT NULL REFERENCES factures(id),
	source        TEXT NOT NULL CHECK (source IN ('consultation', 'examen', 'ordonnance', 'vente', 'acte', 'sejour')),
	source_id     INTEGER,
	code          TEXT NOT NULL DEFAULT '',
	libelle       TEXT NOT NULL,
	quantite      INTEGER NOT NULL DEFAULT 1,
	prix_unitaire INTEGER NOT NULL,
	ordre         INTEGER NOT NULL
);
INSERT INTO lignes_facture_nouvelle (id, facture_id, source, source_id, code, libelle, quantite, prix_unitaire, ordre)
	SELECT id, facture_id, source, source_id, code, libelle, quantite, prix_unitaire, ordre FROM lignes_facture;
DROP TABLE lignes_facture;
ALTER TABLE lignes_facture_nouvelle RENAME TO lignes_facture;
CREATE INDEX lignes_facture_facture ON lignes_facture(facture_id);
CREATE INDEX lignes_facture_source ON lignes_facture(source, source_id);
`

const migrationEspacePatient = `
-- Accès d'un patient à son espace : un code donné par la clinique (seule
-- son empreinte est gardée). Un nouveau code remplace l'ancien.
CREATE TABLE acces_patients (
	patient_id INTEGER PRIMARY KEY REFERENCES patients(id),
	code_hash  TEXT NOT NULL,
	actif      INTEGER NOT NULL DEFAULT 1,
	cree_le    TEXT NOT NULL,
	cree_par   TEXT NOT NULL,
	retire_le  TEXT,
	retire_par TEXT NOT NULL DEFAULT ''
);

-- Sessions et essais de connexion des patients. Propres à chaque serveur
-- (celui de la clinique ou le serveur en ligne) : jamais synchronisés.
CREATE TABLE sessions_patients (
	jeton_hash        TEXT PRIMARY KEY,
	patient_id        INTEGER NOT NULL,
	cree_le           TEXT NOT NULL,
	derniere_activite TEXT NOT NULL
);
CREATE TABLE connexions_patients (
	patient_id         INTEGER PRIMARY KEY,
	echecs             INTEGER NOT NULL DEFAULT 0,
	bloque_jusqua      TEXT,
	derniere_connexion TEXT
);
`
