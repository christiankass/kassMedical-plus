package accueil

import "testing"

func TestTeleconsultation(t *testing.T) {
	k := preparer(t)
	// Sans médecin : refusé, il faut savoir qui appellera.
	_, err := PrendreRendezVous(k.db, NouveauRendezVous{PatientID: k.josephine, Debut: "2026-10-20T10:00",
		Orientation: Orientation{ServiceID: &k.service}, Teleconsultation: true}, "accueil")
	saisie(t, err, "médecin qui fera la téléconsultation")

	// La salle est ignorée, le prix du type de consultation est figé.
	id, err := PrendreRendezVous(k.db, NouveauRendezVous{PatientID: k.josephine, Debut: "2026-10-20T10:00",
		Orientation: Orientation{MedecinID: &k.medecin, SalleID: &k.salle, TypeConsultationID: &k.type_}, Teleconsultation: true}, "accueil")
	if err != nil {
		t.Fatal(err)
	}
	r, err := LireRendezVous(k.db, id)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Teleconsultation || r.SalleID != nil || r.Prix != 15000 {
		t.Fatalf("rendez-vous mal noté : %+v", r)
	}
	// Un rendez-vous ordinaire ne fige pas de prix.
	id2, err := PrendreRendezVous(k.db, NouveauRendezVous{PatientID: k.pierre, Debut: "2026-10-20T11:00",
		Orientation: Orientation{MedecinID: &k.medecin, TypeConsultationID: &k.type_}}, "accueil")
	if err != nil {
		t.Fatal(err)
	}
	if r2, _ := LireRendezVous(k.db, id2); r2.Prix != 0 || r2.Teleconsultation {
		t.Fatalf("rendez-vous ordinaire : %+v", r2)
	}

	l, err := TeleconsultationsDuJour(k.db, k.medecin)
	if err != nil || len(l) != 1 || l[0].ID != id {
		t.Fatalf("téléconsultations du jour : %v %+v", err, l)
	}
	if l, _ := TeleconsultationsDuJour(k.db, k.autre); len(l) != 0 {
		t.Fatalf("l'autre médecin n'en a pas : %+v", l)
	}

	// Seul le médecin du rendez-vous la commence.
	_, err = CommencerTeleconsultation(k.db, id, k.autre, "dr.ilunga")
	saisie(t, err, "autre médecin")
	_, err = CommencerTeleconsultation(k.db, id2, k.medecin, "dr.tshibanda")
	saisie(t, err, "n'est pas une téléconsultation")

	p, err := CommencerTeleconsultation(k.db, id, k.medecin, "dr.tshibanda")
	if err != nil {
		t.Fatal(err)
	}
	// Le prix est déjà sur le rendez-vous : le passage ne le refait pas payer.
	if p.Prix != 0 || p.RendezVousID == nil || *p.RendezVousID != id {
		t.Fatalf("passage : %+v", p)
	}
	// Recommencer renvoie le même passage.
	p2, err := CommencerTeleconsultation(k.db, id, k.medecin, "dr.tshibanda")
	if err != nil || p2.ID != p.ID {
		t.Fatalf("deuxième fois : %v %+v", err, p2)
	}
	if rdv, _ := RendezVousDuPassage(k.db, p.ID); rdv == nil || rdv.ID != id {
		t.Fatalf("rendez-vous du passage : %+v", rdv)
	}

	// Commencée, elle reste dans les prochains rendez-vous du patient
	// (il peut encore rejoindre l'appel), pas dans les passés.
	prochains, _ := ProchainsRendezVous(k.db, k.josephine)
	passes, _ := RendezVousPasses(k.db, k.josephine, 10)
	if len(prochains) != 1 || len(passes) != 0 {
		t.Fatalf("prochains %+v, passés %+v", prochains, passes)
	}
	// Finie (patient sorti de la file) : elle passe dans les passés.
	if err := ChangerStatut(k.db, p.ID, "consultation"); err != nil {
		t.Fatal(err)
	}
	if err := ChangerStatut(k.db, p.ID, "sorti"); err != nil {
		t.Fatal(err)
	}
	prochains, _ = ProchainsRendezVous(k.db, k.josephine)
	passes, _ = RendezVousPasses(k.db, k.josephine, 10)
	if len(prochains) != 0 || len(passes) != 1 {
		t.Fatalf("après la fin : prochains %+v, passés %+v", prochains, passes)
	}
}
