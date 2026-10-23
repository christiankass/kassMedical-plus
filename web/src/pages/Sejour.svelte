<script>
  import { onMount } from 'svelte';
  import { api, age, date, dateHeure, jourLong, decalerJour, montant, majuscule } from '../lib/api.js';
  import Courbe from '../lib/Courbe.svelte';

  // Dossier d'un séjour d'hospitalisation : le traitement et ses prises
  // (plan de prise), le dossier de soins avec les courbes, les comptes
  // rendus opératoires, le parcours et les frais. Le médecin prescrit et
  // rédige ; médecins et infirmiers notent les prises et les soins.
  let { id, onSessionPerdue } = $props();

  const onglets = [
    { id: 'traitement', titre: 'Plan de prise' },
    { id: 'soins', titre: 'Dossier de soins' },
    { id: 'operatoire', titre: 'Compte rendu opératoire' },
    { id: 'parcours', titre: 'Parcours et frais' },
  ];
  let onglet = $state('traitement');
  let d = $state(null);
  let jour = $state('');
  let erreur = $state(null);
  let erreurAction = $state('');
  let message = $state('');
  let envoi = $state(false);

  onMount(() => {
    charger();
    const minuteur = setInterval(() => {
      if (!envoi && !prise && !formulaireOuvert()) charger();
    }, 60000);
    return () => clearInterval(minuteur);
  });

  async function charger() {
    try {
      d = await api.hospitalisation.dossier(id, jour);
      jour = d.jour;
      erreur = null;
    } catch (e) {
      if (e.statut === 401) onSessionPerdue(e.message);
      else erreur = e;
    }
  }

  // agir lance une action, affiche le message et recharge le dossier.
  async function agir(appel, texte) {
    erreurAction = message = '';
    envoi = true;
    try {
      await appel();
      message = texte;
      await charger();
      return true;
    } catch (e) {
      if (e.statut === 401) onSessionPerdue(e.message);
      else erreurAction = e.message;
      return false;
    } finally {
      envoi = false;
    }
  }

  let s = $derived(d?.sejour);
  let ouvert = $derived(s?.statut === 'en_cours');
  const jours = (n) => (n > 1 ? `${n} jours` : '1 jour');
  const libellesSortie = { gueri: 'Guéri', ameliore: 'Amélioré', transfere: 'Transféré', contre_avis: 'Contre avis médical', evade: 'Parti sans autorisation', decede: 'Décédé' };
  const formulaireOuvert = () => nouvellePrescription || compteRendu || observationEnCours();

  // ---------- Plan de prise ----------
  const statuts = [
    { id: 'administre', titre: 'Administré' },
    { id: 'refuse', titre: 'Refusé' },
    { id: 'reporte', titre: 'Reporté' },
  ];
  const libelleStatut = { administre: 'Donné', refuse: 'Refusé', reporte: 'Reporté' };
  let prise = $state(null); // { prescription, heure, statut, note }

  function changerJour(n) {
    jour = n === 0 ? d.aujourdhui : decalerJour(jour, n);
    prise = null;
    charger();
  }

  let actives = $derived(d?.traitement.filter((p) => !p.arreteeLe || p.prises.length) ?? []);
  let arretees = $derived(d?.traitement.filter((p) => p.arreteeLe && !p.prises.length) ?? []);
  let aFaire = $derived(actives.flatMap((p) => p.prises.filter((x) => !x.statut || x.statut === 'reporte')));
  let enRetard = $derived(aFaire.filter((x) => x.passee));
  const notable = (x) => ouvert && jour <= d.aujourdhui && (!x.statut || x.statut === 'reporte');
  const periode = (p) => (p.fin ? `du ${date(p.debut)} au ${date(p.fin)}` : `depuis le ${date(p.debut)}`);

  function ouvrirPrise(p, x) {
    erreurAction = message = '';
    prise = prise?.prescription.id === p.id && prise.heure === x.heure ? null : { prescription: p, heure: x.heure, statut: 'administre', note: '' };
  }
  async function noter(ev) {
    ev.preventDefault();
    const p = prise.prescription;
    const texte = `${p.medicament} de ${prise.heure} : ${libelleStatut[prise.statut].toLowerCase()}.`;
    if (await agir(() => api.hospitalisation.noterPrise(p.id, { jour, heure: prise.heure, statut: prise.statut, note: prise.note }), texte)) prise = null;
  }

  // Prescription (médecin)
  let nouvellePrescription = $state(null);
  let resultats = $state([]);
  let recherche;
  const frequences = [
    { titre: '1 fois par jour', horaires: '8h' },
    { titre: '2 fois', horaires: '8h, 20h' },
    { titre: '3 fois', horaires: '8h, 14h, 20h' },
    { titre: '4 fois', horaires: '6h, 12h, 18h, 0h' },
  ];
  function prescrireOuvrir() {
    erreurAction = message = '';
    nouvellePrescription = { produitId: null, medicament: '', dose: '', voie: '', horaires: '8h, 20h', jours: '', debut: d.aujourdhui, consignes: '' };
  }
  function frappeMedicament() {
    nouvellePrescription.produitId = null;
    clearTimeout(recherche);
    const q = nouvellePrescription.medicament.trim();
    if (q.length < 2) {
      resultats = [];
      return;
    }
    recherche = setTimeout(async () => {
      try {
        resultats = (await api.consultations.produits(q)).slice(0, 8);
      } catch {
        resultats = [];
      }
    }, 200);
  }
  const libelleProduit = (p) => [p.nom, p.dosage, p.forme].filter(Boolean).join(' ');
  function choisirProduit(p) {
    nouvellePrescription.produitId = p.id;
    nouvellePrescription.medicament = libelleProduit(p);
    resultats = [];
    setTimeout(() => document.getElementById('presc-dose')?.focus(), 0);
  }
  async function prescrire(ev) {
    ev.preventDefault();
    const n = nouvellePrescription;
    const corps = { ...n, jours: n.jours === '' ? 0 : Number(n.jours) };
    if (await agir(() => api.hospitalisation.prescrire(id, corps), `${n.medicament} ajouté au traitement.`)) nouvellePrescription = null;
  }
  let arretDemande = $state(null);
  async function arreter(p) {
    if (await agir(() => api.hospitalisation.arreter(p.id), `${p.medicament} est arrêté.`)) arretDemande = null;
  }

  // ---------- Dossier de soins ----------
  const champsConstantes = [
    { cle: 'temperature', libelle: 'Température', unite: '°C', exemple: '37,2' },
    { cle: 'tensionSystolique', libelle: 'Tension haute', unite: 'mmHg', exemple: '120' },
    { cle: 'tensionDiastolique', libelle: 'Tension basse', unite: 'mmHg', exemple: '80' },
    { cle: 'pouls', libelle: 'Pouls', unite: '/min', exemple: '72' },
    { cle: 'frequenceResp', libelle: 'Respiration', unite: '/min', exemple: '16' },
    { cle: 'spo2', libelle: 'SpO₂', unite: '%', exemple: '98' },
    { cle: 'glycemie', libelle: 'Glycémie', unite: 'g/L', exemple: '0,95' },
    { cle: 'poids', libelle: 'Poids', unite: 'kg', exemple: '68' },
  ];
  const observationVide = () => ({ observation: '', soins: '', constantes: Object.fromEntries(champsConstantes.map((c) => [c.cle, ''])) });
  let obs = $state(observationVide());
  const observationEnCours = () => obs.observation.trim() || obs.soins.trim() || Object.values(obs.constantes).some((v) => String(v).trim());

  async function observer(ev) {
    ev.preventDefault();
    erreurAction = '';
    let constantes = {};
    for (const c of champsConstantes) {
      const brut = String(obs.constantes[c.cle]).trim().replace(',', '.');
      if (brut === '') continue;
      const n = Number(brut);
      if (!Number.isFinite(n)) {
        erreurAction = `${c.libelle} : écrivez seulement un nombre (par exemple ${c.exemple}).`;
        return;
      }
      constantes[c.cle] = n;
    }
    if (!Object.keys(constantes).length) constantes = null;
    if (await agir(() => api.hospitalisation.observer(id, { observation: obs.observation, soins: obs.soins, constantes }), 'Ajouté au dossier de soins.'))
      obs = observationVide();
  }
  const fmt = (v) => String(Math.round(v * 100) / 100).replace('.', ',');
  function resumeConstantes(c) {
    const l = [];
    if (c.temperature != null) l.push({ t: `${fmt(c.temperature)} °C`, a: c.anomalies?.temperature });
    if (c.tensionSystolique != null) l.push({ t: `TA ${c.tensionSystolique}/${c.tensionDiastolique}`, a: c.anomalies?.tensionSystolique || c.anomalies?.tensionDiastolique });
    if (c.pouls != null) l.push({ t: `pouls ${c.pouls}`, a: c.anomalies?.pouls });
    if (c.frequenceResp != null) l.push({ t: `FR ${c.frequenceResp}`, a: c.anomalies?.frequenceResp });
    if (c.spo2 != null) l.push({ t: `SpO₂ ${c.spo2} %`, a: c.anomalies?.spo2 });
    if (c.glycemie != null) l.push({ t: `glycémie ${fmt(c.glycemie)} g/L`, a: c.anomalies?.glycemie });
    if (c.poids != null) l.push({ t: `${fmt(c.poids)} kg` });
    return l;
  }
  const roles = { medecin: 'Médecin', infirmier: 'Infirmier' };
  let adulte = $derived(s && (s.patient.age < 0 || s.patient.age >= 18));

  // ---------- Compte rendu opératoire ----------
  let compteRendu = $state(null);
  let modeleChoisi = $state('');
  let nomModele = $state('');
  let ouvertCR = $state(null); // compte rendu déplié
  function nouveauCR() {
    erreurAction = message = '';
    modeleChoisi = nomModele = '';
    compteRendu = {
      id: 0, dateOperation: d.aujourdhui, heureDebut: '', heureFin: '', chirurgienId: d.medecin ? d.moiId : d.medecins[0]?.id,
      aides: '', anesthesiste: '', instrumentiste: '', indication: '', acte: '', anesthesie: '', deroulement: '', suites: '',
    };
  }
  function corrigerCR(c) {
    erreurAction = message = '';
    modeleChoisi = nomModele = '';
    compteRendu = { ...c };
  }
  function appliquerModele() {
    const m = d.modeles.find((x) => x.id === Number(modeleChoisi));
    if (!m) return;
    for (const cle of ['indication', 'acte', 'anesthesie', 'deroulement', 'suites']) if (m[cle]) compteRendu[cle] = m[cle];
    nomModele = m.nom;
  }
  async function enregistrerCR(ev) {
    ev.preventDefault();
    const corriger = compteRendu.id;
    if (await agir(() => api.hospitalisation.enregistrerCompteRendu(id, { ...compteRendu, chirurgienId: Number(compteRendu.chirurgienId) }),
      corriger ? 'Compte rendu corrigé.' : 'Compte rendu opératoire enregistré.')) compteRendu = null;
  }
  async function enregistrerModele() {
    const c = compteRendu;
    await agir(() => api.hospitalisation.enregistrerModele({ nom: nomModele, indication: c.indication, acte: c.acte, anesthesie: c.anesthesie, deroulement: c.deroulement, suites: c.suites }),
      `Modèle « ${nomModele.trim()} » enregistré : il sera proposé pour les prochains comptes rendus.`);
  }

  let totalFrais = $derived(d?.frais.reduce((t, f) => t + f.jours * f.prixJour, 0) ?? 0);
</script>

{#if erreur}
  <div class="carte refus">
    <h1>{erreur.statut === 404 ? 'Séjour introuvable' : 'Erreur'}</h1>
    <p>{erreur.message}</p>
    <a href="#/module/hospitalisation">Retour à la carte des lits</a>
  </div>
{:else if !d}
  <p>Chargement…</p>
{:else}
  <a class="retour petit" href="#/module/hospitalisation">← Carte des lits</a>

  <header class="bandeau-patient carte">
    <div class="pile" style="gap:0.3rem">
      <div class="rangee">
        <h1>{s.patient.nomComplet}</h1>
        {#if ouvert}
          <span class="puce lit-occupe">Hospitalisé{s.patient.sexe === 'F' ? 'e' : ''}</span>
        {:else}
          <span class="puce sortie-{s.modeSortie}">Sorti · {libellesSortie[s.modeSortie]}</span>
        {/if}
      </div>
      <p class="infos-patient">
        <a class="mono" href="#/module/patients/{s.patient.id}">{s.patient.numero}</a>
        <span>{s.patient.sexe === 'F' ? 'Femme' : 'Homme'}, {age(s.patient.age)}</span>
        <span>Séjour <span class="mono">{s.numero}</span></span>
        <span>Lit <strong>{s.lit}</strong> · {s.service}</span>
      </p>
      <p class="petit">
        Entré{s.patient.sexe === 'F' ? 'e' : ''} le {dateHeure(s.admisLe)}{s.sortiLe ? `, sorti${s.patient.sexe === 'F' ? 'e' : ''} le ${dateHeure(s.sortiLe)}` : ''} · {jours(s.jours)} · {s.medecin}
      </p>
      <p><span class="etiquette">Motif</span> {s.motif}</p>
    </div>
  </header>

  <div class="onglets" role="tablist">
    {#each onglets as o (o.id)}
      <button role="tab" aria-selected={onglet === o.id} class:actif={onglet === o.id} onclick={() => { onglet = o.id; erreurAction = message = ''; }}>
        {o.titre}{#if o.id === 'traitement' && ouvert && enRetard.length && jour === d.aujourdhui}<span class="pastille-retard">{enRetard.length}</span>{/if}
      </button>
    {/each}
  </div>

  {#if message}<p class="succes" role="status">{message}</p>{/if}
  {#if erreurAction}<p class="alerte" role="alert">{erreurAction}</p>{/if}

  {#if onglet === 'traitement'}
    <section class="pile">
      <div class="entete">
        <div class="navigation-jour rangee">
          <button class="discret petit-bouton" aria-label="Jour précédent" onclick={() => changerJour(-1)}>←</button>
          <strong>{majuscule(jourLong(jour))}</strong>
          <button class="discret petit-bouton" aria-label="Jour suivant" onclick={() => changerJour(1)}>→</button>
          {#if jour !== d.aujourdhui}<button class="secondaire petit-bouton" onclick={() => changerJour(0)}>Aujourd'hui</button>{/if}
        </div>
        {#if d.medecin && ouvert && !nouvellePrescription}
          <button onclick={prescrireOuvrir}>Prescrire un médicament</button>
        {/if}
      </div>

      {#if ouvert && jour === d.aujourdhui && actives.length}
        <p class="petit">
          {#if aFaire.length === 0}
            Toutes les prises du jour sont notées.
          {:else}
            {aFaire.length} prise{aFaire.length > 1 ? 's' : ''} à noter aujourd'hui{#if enRetard.length}, dont <strong class="texte-retard">{enRetard.length} en retard</strong>{/if}.
          {/if}
        </p>
      {/if}

      {#if nouvellePrescription}
        <form class="panneau pile" onsubmit={prescrire}>
          <h2>Prescrire un médicament</h2>
          <div class="grille-champs">
            <div class="champ large" style="position:relative">
              <label for="presc-medicament">Médicament</label>
              <input id="presc-medicament" bind:value={nouvellePrescription.medicament} oninput={frappeMedicament} autocomplete="off" maxlength="120" required placeholder="Chercher dans la pharmacie ou écrire le nom" />
              {#if resultats.length}
                <ul class="suggestions" role="listbox">
                  {#each resultats as p (p.id)}
                    <li><button type="button" class="suggestion" onclick={() => choisirProduit(p)}>{libelleProduit(p)} <span class="petit">· stock {p.stock}</span></button></li>
                  {/each}
                </ul>
              {/if}
            </div>
            <label class="champ">Dose à chaque prise <input id="presc-dose" bind:value={nouvellePrescription.dose} maxlength="80" required placeholder="1 g, 2 comprimés…" /></label>
            <label class="champ">Voie
              <input id="presc-voie" bind:value={nouvellePrescription.voie} list="voies" maxlength="40" placeholder="Orale, IV…" />
              <datalist id="voies">{#each d.voies as v (v)}<option value={v}></option>{/each}</datalist>
            </label>
            <div class="champ large">
              <label for="presc-horaires">Heures des prises</label>
              <input id="presc-horaires" bind:value={nouvellePrescription.horaires} required placeholder="8h, 14h, 20h" />
              <div class="rangee">
                {#each frequences as f (f.titre)}
                  <button type="button" class="pastille" class:choisie={nouvellePrescription.horaires === f.horaires} aria-pressed={nouvellePrescription.horaires === f.horaires} onclick={() => (nouvellePrescription.horaires = f.horaires)}>{f.titre}</button>
                {/each}
              </div>
            </div>
            <label class="champ">À partir du <input id="presc-debut" type="date" bind:value={nouvellePrescription.debut} /></label>
            <label class="champ">Pendant (jours)
              <input id="presc-jours" type="number" min="1" max="365" bind:value={nouvellePrescription.jours} placeholder="Vide : jusqu'à l'arrêt" />
            </label>
            <label class="champ large">Consignes (facultatif)
              <input id="presc-consignes" bind:value={nouvellePrescription.consignes} maxlength="300" placeholder="À diluer dans 100 ml de sérum salé, après le repas…" />
            </label>
          </div>
          <div class="rangee">
            <button type="submit" disabled={envoi}>{envoi ? 'Enregistrement…' : 'Ajouter au traitement'}</button>
            <button type="button" class="discret" onclick={() => (nouvellePrescription = null)}>Annuler</button>
          </div>
        </form>
      {/if}

      {#if actives.length === 0 && !nouvellePrescription}
        <div class="carte vide-carte">
          <p>Aucun médicament prévu ce jour.</p>
          <p class="petit">{d.medecin ? 'Ajoutez le traitement avec « Prescrire un médicament ».' : 'Le médecin prescrit le traitement ; il apparaîtra ici avec les heures de prise.'}</p>
        </div>
      {/if}

      {#each actives as p (p.id)}
        <article class="ligne-traitement carte" class:arretee={p.arreteeLe}>
          <div class="pile" style="gap:0.25rem">
            <div class="rangee" style="justify-content:space-between">
              <h3>{p.medicament} <span class="dose">{p.dose}</span></h3>
              {#if p.arreteeLe}
                <span class="puce inactif">Arrêté le {dateHeure(p.arreteeLe)}</span>
              {:else if d.medecin && ouvert}
                {#if arretDemande === p.id}
                  <span class="rangee">
                    <span class="petit">Arrêter ce traitement ?</span>
                    <button class="danger petit-bouton" disabled={envoi} onclick={() => arreter(p)}>Oui, arrêter</button>
                    <button class="discret petit-bouton" onclick={() => (arretDemande = null)}>Non</button>
                  </span>
                {:else}
                  <button class="discret petit-bouton" onclick={() => (arretDemande = p.id)}>Arrêter</button>
                {/if}
              {/if}
            </div>
            <p class="petit">
              {p.voie ? `${p.voie} · ` : ''}{p.horaires.length} prise{p.horaires.length > 1 ? 's' : ''} par jour · {periode(p)} · prescrit par {p.prescritPar}
            </p>
            {#if p.consignes}<p class="petit"><em>{p.consignes}</em></p>{/if}
          </div>
          <div class="prises" role="group" aria-label="Prises de {p.medicament}">
            {#if p.prises.length === 0}<span class="petit">Pas de prise ce jour{p.debut === jour ? ' : les premières heures étaient passées à la prescription' : ''}.</span>{/if}
            {#each p.prises as x (x.heure)}
              {@const retard = ouvert && x.passee && (!x.statut || x.statut === 'reporte')}
              <button type="button" class="prise prise-{x.statut || 'a-faire'}" class:retard
                aria-pressed={prise?.prescription.id === p.id && prise.heure === x.heure}
                disabled={!notable(x)} onclick={() => ouvrirPrise(p, x)}
                title={x.statut ? `${libelleStatut[x.statut]} par ${x.par} le ${dateHeure(x.le)}${x.note ? ' : ' + x.note : ''}` : retard ? 'En retard' : 'À donner'}>
                <span class="mono heure-prise">{x.heure}</span>
                <span class="etat-prise">{x.statut ? libelleStatut[x.statut] : retard ? 'En retard' : 'À donner'}</span>
                {#if x.note}<span class="note-prise">{x.note}</span>{/if}
              </button>
            {/each}
          </div>
          {#if prise?.prescription.id === p.id}
            <form class="noter-prise pile" onsubmit={noter}>
              <span class="etiquette">Prise de {prise.heure}</span>
              <div class="rangee" role="radiogroup" aria-label="Résultat de la prise">
                {#each statuts as st (st.id)}
                  <button type="button" class="choix-statut statut-{st.id}" role="radio" aria-checked={prise.statut === st.id} onclick={() => (prise.statut = st.id)}>{st.titre}</button>
                {/each}
              </div>
              <label class="champ">{prise.statut === 'administre' ? 'Remarque (facultatif)' : prise.statut === 'refuse' ? 'Pourquoi le patient refuse ?' : 'Pourquoi reporter ? Jusqu’à quand ?'}
                <input id="prise-note" bind:value={prise.note} maxlength="200" required={prise.statut !== 'administre'} />
              </label>
              <div class="rangee">
                <button type="submit" disabled={envoi}>{envoi ? 'Enregistrement…' : 'Noter la prise'}</button>
                <button type="button" class="discret" onclick={() => (prise = null)}>Annuler</button>
              </div>
            </form>
          {/if}
        </article>
      {/each}

      {#if arretees.length}
        <details class="arretes">
          <summary>Traitements arrêtés ({arretees.length})</summary>
          <ul>
            {#each arretees as p (p.id)}
              <li>{p.medicament} {p.dose} · {periode(p)} · arrêté le {dateHeure(p.arreteeLe)} par {p.arreteePar}</li>
            {/each}
          </ul>
        </details>
      {/if}
    </section>
  {:else if onglet === 'soins'}
    <section class="pile">
      {#if ouvert}
        <form class="panneau pile" onsubmit={observer}>
          <div class="entete">
            <h2>Nouvelle entrée</h2>
            <span class="petit">La date et l'heure sont ajoutées toutes seules. Remplissez seulement ce qui sert.</span>
          </div>
          <div class="grille-champs">
            <label class="champ">Observation
              <textarea id="obs-observation" bind:value={obs.observation} maxlength="2000" rows="3" placeholder="État du patient, plaintes, évolution…"></textarea>
            </label>
            <label class="champ">Soins réalisés
              <textarea id="obs-soins" bind:value={obs.soins} maxlength="1000" rows="3" placeholder="Pansement, pose de sonde, toilette…"></textarea>
            </label>
          </div>
          <div class="grille-constantes">
            {#each champsConstantes as c (c.cle)}
              <label class="champ">
                {c.libelle}
                <span class="avec-unite">
                  <input id="obs-{c.cle}" inputmode="decimal" autocomplete="off" placeholder={c.exemple} bind:value={obs.constantes[c.cle]} />
                  <span class="unite">{c.unite}</span>
                </span>
              </label>
            {/each}
          </div>
          <div><button type="submit" disabled={envoi}>{envoi ? 'Enregistrement…' : 'Ajouter au dossier de soins'}</button></div>
        </form>
      {/if}

      {#if d.constantes.length}
        <h2>Évolution pendant le séjour</h2>
        <div class="grille-courbes">
          <Courbe titre="Température" unite="°C" mesures={d.constantes} series={[{ cle: 'temperature', libelle: 'Température' }]} norme={{ bas: 36, haut: 38 }} />
          <Courbe titre="Tension artérielle" unite="mmHg" mesures={d.constantes}
            series={[{ cle: 'tensionSystolique', libelle: 'Haute (systolique)' }, { cle: 'tensionDiastolique', libelle: 'Basse (diastolique)' }]} />
          <Courbe titre="Pouls" unite="/min" mesures={d.constantes} series={[{ cle: 'pouls', libelle: 'Pouls' }]} norme={adulte ? { bas: 60, haut: 100 } : null} />
          <Courbe titre="SpO₂" unite="%" mesures={d.constantes} series={[{ cle: 'spo2', libelle: 'SpO₂' }]} norme={{ bas: 95, haut: 100 }} />
          <Courbe titre="Glycémie" unite="g/L" mesures={d.constantes} series={[{ cle: 'glycemie', libelle: 'Glycémie' }]} norme={{ bas: 0.7, haut: 1.26 }} />
        </div>
      {/if}

      <h2>Fil du séjour <span class="compte">{d.observations.length}</span></h2>
      {#if d.observations.length === 0}
        <p class="petit">Aucune observation pour l'instant.</p>
      {:else}
        <ol class="fil-soins">
          {#each d.observations as o (o.id)}
            <li class="carte">
              <div class="rangee" style="justify-content:space-between">
                <strong>{dateHeure(o.le)}</strong>
                <span class="petit">{o.par} · {roles[o.role] ?? o.role}</span>
              </div>
              {#if o.constantes}
                <p class="constantes-fil">
                  {#each resumeConstantes(o.constantes) as c, i (i)}<span class="mono" class:anomalie={c.a}>{c.t}{c.a === 'haut' ? ' ↑' : c.a === 'bas' ? ' ↓' : ''}</span>{/each}
                </p>
              {/if}
              {#if o.observation}<p class="texte-libre">{o.observation}</p>{/if}
              {#if o.soins}<p class="texte-libre"><span class="etiquette">Soins</span> {o.soins}</p>{/if}
            </li>
          {/each}
        </ol>
      {/if}
    </section>
  {:else if onglet === 'operatoire'}
    <section class="pile">
      {#if compteRendu}
        <form class="panneau pile" onsubmit={enregistrerCR}>
          <div class="entete">
            <h2>{compteRendu.id ? 'Corriger le compte rendu' : 'Nouveau compte rendu opératoire'}</h2>
            {#if d.modeles.length && !compteRendu.id}
              <label class="champ" style="min-width:16rem">Partir d'un modèle
                <select id="cr-modele" bind:value={modeleChoisi} onchange={appliquerModele}>
                  <option value="">Aucun</option>
                  {#each d.modeles as m (m.id)}<option value={String(m.id)}>{m.nom}</option>{/each}
                </select>
              </label>
            {/if}
          </div>
          <fieldset class="pile">
            <legend class="etiquette">Intervention et équipe</legend>
            <div class="grille-champs">
              <label class="champ">Date <input id="cr-date" type="date" bind:value={compteRendu.dateOperation} max={d.aujourdhui} required /></label>
              <label class="champ">Début <input id="cr-debut" type="time" bind:value={compteRendu.heureDebut} /></label>
              <label class="champ">Fin <input id="cr-fin" type="time" bind:value={compteRendu.heureFin} /></label>
              <label class="champ">Chirurgien
                <select id="cr-chirurgien" bind:value={compteRendu.chirurgienId}>
                  {#each d.medecins as m (m.id)}<option value={m.id}>{m.nomComplet}</option>{/each}
                </select>
              </label>
              <label class="champ">Aide(s) opératoire(s) <input id="cr-aides" bind:value={compteRendu.aides} maxlength="200" /></label>
              <label class="champ">Anesthésiste <input id="cr-anesthesiste" bind:value={compteRendu.anesthesiste} maxlength="120" /></label>
              <label class="champ">Instrumentiste <input id="cr-instrumentiste" bind:value={compteRendu.instrumentiste} maxlength="120" /></label>
            </div>
          </fieldset>
          <fieldset class="pile">
            <legend class="etiquette">Compte rendu</legend>
            <div class="grille-champs">
              <label class="champ large">Indication <textarea id="cr-indication" bind:value={compteRendu.indication} rows="2" maxlength="1000" required placeholder="Pourquoi opérer ?"></textarea></label>
              <label class="champ large">Acte réalisé <input id="cr-acte" bind:value={compteRendu.acte} maxlength="300" required placeholder="Césarienne segmentaire…" /></label>
              <label class="champ">Anesthésie
                <input id="cr-anesthesie" bind:value={compteRendu.anesthesie} list="anesthesies" maxlength="80" required />
                <datalist id="anesthesies">{#each d.anesthesies as a (a)}<option value={a}></option>{/each}</datalist>
              </label>
              <label class="champ large">Déroulement
                <textarea id="cr-deroulement" class="texte-long" bind:value={compteRendu.deroulement} rows="9" maxlength="6000" required placeholder="Installation, voie d'abord, constatations, gestes, fermeture…"></textarea>
              </label>
              <label class="champ large">Suites et consignes (facultatif)
                <textarea id="cr-suites" bind:value={compteRendu.suites} rows="3" maxlength="2000" placeholder="Surveillance, antibiotiques, lever, ablation des fils…"></textarea>
              </label>
            </div>
          </fieldset>
          <div class="rangee" style="justify-content:space-between">
            <div class="rangee">
              <button type="submit" disabled={envoi}>{envoi ? 'Enregistrement…' : 'Enregistrer le compte rendu'}</button>
              <button type="button" class="discret" onclick={() => (compteRendu = null)}>Annuler</button>
            </div>
            <div class="rangee enregistrer-modele">
              <label for="cr-nom-modele" class="petit">Garder comme modèle :</label>
              <input id="cr-nom-modele" bind:value={nomModele} maxlength="80" placeholder="Nom du modèle (ex. Césarienne)" aria-label="Nom du modèle" />
              <button type="button" class="secondaire" disabled={envoi || !nomModele.trim() || !compteRendu.deroulement.trim()} onclick={enregistrerModele}>Enregistrer comme modèle</button>
            </div>
          </div>
        </form>
      {:else if d.medecin && ouvert}
        <div><button onclick={nouveauCR}>Rédiger un compte rendu opératoire</button></div>
      {/if}

      {#if d.comptesRendus.length === 0 && !compteRendu}
        <div class="carte vide-carte">
          <p>Aucun compte rendu opératoire dans ce séjour.</p>
          <p class="petit">Le chirurgien le rédige après l'intervention. Il peut partir d'un modèle et enregistrer les siens.</p>
        </div>
      {/if}

      {#each d.comptesRendus as c (c.id)}
        <article class="carte pile compte-rendu">
          <div class="entete">
            <div class="pile">
              <h3>{c.acte}</h3>
              <span class="petit">
                {date(c.dateOperation)}{c.heureDebut ? `, ${c.heureDebut}${c.heureFin ? ' à ' + c.heureFin : ''}` : ''} · {c.chirurgien} · {c.anesthesie}
              </span>
            </div>
            <div class="rangee">
              <button class="discret petit-bouton" aria-expanded={ouvertCR === c.id} onclick={() => (ouvertCR = ouvertCR === c.id ? null : c.id)}>{ouvertCR === c.id ? 'Replier' : 'Lire'}</button>
              <a class="bouton secondaire petit-bouton" href="#/imprimer/compte-rendu/{c.id}" target="_blank" rel="noopener">Imprimer</a>
              {#if d.medecin && ouvert}<button class="secondaire petit-bouton" onclick={() => corrigerCR(c)}>Corriger</button>{/if}
            </div>
          </div>
          {#if ouvertCR === c.id}
            <dl class="detail-cr">
              {#if c.aides || c.anesthesiste || c.instrumentiste}
                <div><dt class="etiquette">Équipe</dt><dd>
                  Chirurgien : {c.chirurgien}{c.aides ? ` · Aide(s) : ${c.aides}` : ''}{c.anesthesiste ? ` · Anesthésiste : ${c.anesthesiste}` : ''}{c.instrumentiste ? ` · Instrumentiste : ${c.instrumentiste}` : ''}
                </dd></div>
              {/if}
              <div><dt class="etiquette">Indication</dt><dd class="texte-libre">{c.indication}</dd></div>
              <div><dt class="etiquette">Déroulement</dt><dd class="texte-libre">{c.deroulement}</dd></div>
              {#if c.suites}<div><dt class="etiquette">Suites et consignes</dt><dd class="texte-libre">{c.suites}</dd></div>{/if}
            </dl>
            <p class="petit">Rédigé par {c.creePar} le {dateHeure(c.creeLe)}{c.modifieLe ? `, corrigé par ${c.modifiePar} le ${dateHeure(c.modifieLe)}` : ''}</p>
          {/if}
        </article>
      {/each}
    </section>
  {:else}
    <section class="pile">
      <h2>Parcours dans la clinique</h2>
      <ol class="parcours carte">
        {#each d.parcours as m, i (i)}
          <li>
            <strong>{m.lit}</strong> <span class="petit">({m.service}{m.chambre ? `, ${m.chambre}` : ''})</span>
            {m.fin ? `du ${dateHeure(m.debut)} au ${dateHeure(m.fin)}` : `depuis le ${dateHeure(m.debut)}`}{#if m.motif}{' · '}<em>{m.motif}</em>{/if}
          </li>
        {/each}
      </ol>

      <h2>Frais d'hospitalisation</h2>
      <div class="tableau">
        <table>
          <thead><tr><th>Lit</th><th class="nombre">Journées</th><th class="nombre">Prix par jour</th><th class="nombre">Montant</th></tr></thead>
          <tbody>
            {#each d.frais as f, i (i)}
              <tr>
                <td>{f.lit} <span class="petit">· {f.service}</span></td>
                <td class="nombre">{f.jours}</td>
                <td class="nombre mono">{montant(f.prixJour, d.monnaie)}</td>
                <td class="nombre mono">{montant(f.jours * f.prixJour, d.monnaie)}</td>
              </tr>
            {/each}
          </tbody>
          <tfoot><tr><th colspan="3">Total{ouvert ? ' à ce jour' : ''}</th><th class="nombre mono">{montant(totalFrais, d.monnaie)}</th></tr></tfoot>
        </table>
      </div>
      <p class="petit">
        {#if ouvert}
          Chaque journée compte dans le lit où le patient se trouve le soir ; le jour de sortie compte aussi. Ces frais arrivent à la caisse à la sortie du patient, au prix du lit au moment où il y est entré.
        {:else}
          Chaque journée compte dans le lit où le patient se trouve le soir ; le jour de sortie compte aussi. Ces frais sont à la caisse, sous « Hospitalisation {s.numero} ». Les médicaments et examens sont facturés à part.
        {/if}
      </p>
    </section>
  {/if}
{/if}
