<script>
  import { onMount } from 'svelte';
  import { api, age, date, dateHeure, taille, heure, jourLong } from '../lib/api.js';
  import FormulaireIdentite from '../lib/FormulaireIdentite.svelte';
  import Courbe from '../lib/Courbe.svelte';
  import ResultatsExamen from '../lib/ResultatsExamen.svelte';

  // Dossier d'un patient. L'accueil ne voit que l'identité et la prise en
  // charge : le serveur ne lui envoie pas la partie médicale.
  let { id, onSessionPerdue } = $props();

  let d = $state(null);
  let erreur = $state(null);
  let onglet = $state('');
  let message = $state('');
  let erreurAction = $state('');
  let envoi = $state(false);

  onMount(charger);

  async function charger() {
    try {
      d = await api.patients.lire(id);
      if (!onglet) onglet = d.droits.saisitConstantes ? 'constantes' : 'identite';
    } catch (e) {
      if (!gerer(e)) erreur = e;
    }
  }

  function gerer(e) {
    if (e.statut === 401) {
      onSessionPerdue(e.message);
      return true;
    }
    return false;
  }

  // agir lance une action, affiche le message ou l'erreur, puis recharge.
  async function agir(action, texte) {
    message = erreurAction = '';
    envoi = true;
    try {
      await action();
      message = texte;
      await charger();
      return true;
    } catch (e) {
      if (!gerer(e)) erreurAction = e.message;
      return false;
    } finally {
      envoi = false;
    }
  }

  function changerOnglet(o) {
    onglet = o;
    message = erreurAction = '';
  }

  let p = $derived(d?.patient);
  let m = $derived(d?.medical);
  let pecActuelle = $derived(d?.prisesEnCharge[0]);
  let groupe = $derived(m?.groupe ?? []); // ce qu'ont écrit les autres sites du groupe
  // Les allergies notées dans les autres sites s'affichent aussi en tête du
  // dossier, avec le nom du site (sauf si elles sont déjà notées ici).
  let allergiesActives = $derived.by(() => {
    const ici = m?.allergies.filter((a) => a.actif) ?? [];
    const connues = new Set(ici.map((a) => a.substance.trim().toLowerCase()));
    const ailleurs = [];
    for (const s of groupe)
      for (const a of s.allergies) {
        const cle = a.substance.trim().toLowerCase();
        if (connues.has(cle)) continue;
        connues.add(cle);
        ailleurs.push({ ...a, id: `${s.code}-${cle}`, site: s.nom });
      }
    return [...ici, ...ailleurs];
  });
  const nbGroupe = (s) => s.consultations.length + s.examens.length + s.sejours.length;
  const libellesConstantes = {
    temperature: ['Température', '°C'], tension_systolique: ['TA systolique', 'mmHg'], tension_diastolique: ['TA diastolique', 'mmHg'],
    pouls: ['Pouls', '/min'], frequence_resp: ['Fréq. respiratoire', '/min'], spo2: ['SpO₂', '%'], glycemie: ['Glycémie', 'g/L'],
    poids: ['Poids', 'kg'], taille: ['Taille', 'cm'], perimetre_cranien: ['Périmètre crânien', 'cm'], perimetre_abdominal: ['Périmètre abdominal', 'cm'],
  };
  const modesSortie = { gueri: 'guéri', ameliore: 'amélioré', transfere: 'transféré', contre_avis: 'contre avis médical', evade: 'évadé', decede: 'décédé' };
  let onglets = $derived(
    d
      ? [
          ...(d.droits.voitMedical
            ? [
                { id: 'constantes', titre: 'Constantes vitales' },
                { id: 'consultations', titre: `Consultations${m?.consultations.length ? ` (${m.consultations.length})` : ''}` },
                { id: 'examens', titre: "Résultats d'examens" },
                { id: 'medical', titre: 'Antécédents et allergies' },
                { id: 'documents', titre: 'Documents' },
                ...(groupe.length
                  ? [{ id: 'groupe', titre: `Autres sites (${groupe.reduce((n, s) => n + nbGroupe(s), 0)})` }]
                  : []),
              ]
            : []),
          { id: 'identite', titre: 'Identité' },
          { id: 'prise-en-charge', titre: 'Prise en charge' },
          { id: 'espace', titre: 'Espace patient' },
        ]
      : [],
  );

  // ---------- Résultats d'examens ----------
  let examens = $state(null);
  $effect(() => {
    if (onglet === 'examens' && !examens)
      api.patients.examens(id).then(
        (l) => (examens = l),
        (e) => !gerer(e) && (erreurAction = e.message),
      );
  });

  // ---------- Espace patient ----------
  // Le code d'accès n'apparaît que sur la fiche imprimée : c'est la page
  // d'impression qui le demande au serveur. On relit l'état au retour.
  let espace = $state(null);
  let confirmerCode = $state(false);
  let confirmerRetrait = $state(false);
  function chargerEspace() {
    api.patients.acces(id).then(
      (e) => (espace = e),
      (e) => !gerer(e) && (erreurAction = e.message),
    );
  }
  $effect(() => {
    if (onglet !== 'espace') return;
    chargerEspace();
    window.addEventListener('focus', chargerEspace);
    return () => window.removeEventListener('focus', chargerEspace);
  });
  function imprimerFiche() {
    confirmerCode = false;
    window.open(`#/imprimer/acces-patient/${id}`, '_blank');
  }
  async function retirerAcces() {
    if (await agir(() => api.patients.retirerAcces(id), "Accès retiré : le patient ne peut plus ouvrir son espace.")) {
      confirmerRetrait = false;
      chargerEspace();
    }
  }

  // ---------- Consultations ----------
  // Seuls les médecins ouvrent une consultation ; l'infirmier voit la liste.
  async function nouvelleConsultation() {
    message = erreurAction = '';
    try {
      const c = await api.consultations.commencer(Number(id));
      location.hash = `#/module/consultations/${c.id}`;
    } catch (e) {
      if (!gerer(e)) erreurAction = e.message;
    }
  }

  // ---------- Identité ----------
  let edition = $state(null);
  function modifierIdentite() {
    const { id: _i, numero: _n, ancienNumero: _an, actif: _a, creeLe: _c, creePar: _p, ...identite } = p;
    edition = identite;
  }
  async function enregistrerIdentite(ev) {
    ev.preventDefault();
    if (await agir(() => api.patients.modifier(id, edition), 'Identité enregistrée.')) edition = null;
  }
  let confirmerDesactivation = $state(false);

  // ---------- Prise en charge ----------
  let pec = $state(null);
  function ouvrirPec() {
    pec = { organismeId: pecActuelle?.organismeId ?? null, matricule: pecActuelle?.matricule ?? '' };
  }
  async function enregistrerPec(ev) {
    ev.preventDefault();
    if (await agir(() => api.patients.priseEnCharge(id, pec.organismeId, pec.matricule), 'Prise en charge enregistrée.'))
      pec = null;
  }

  // ---------- Antécédents ----------
  let infos = $state(null);
  $effect(() => {
    if (m && !infos) infos = { ...m.infos };
  });
  async function enregistrerInfos(ev) {
    ev.preventDefault();
    await agir(() => api.patients.medical(id, infos), 'Antécédents enregistrés.');
    infos = { ...m.infos };
  }
  const antecedents = [
    { cle: 'antecedentsMedicaux', libelle: 'Antécédents médicaux', aide: 'Maladies connues : HTA, diabète, drépanocytose, VIH, tuberculose…' },
    { cle: 'antecedentsChirurgicaux', libelle: 'Antécédents chirurgicaux', aide: 'Opérations, avec l\'année si possible.' },
    { cle: 'antecedentsFamiliaux', libelle: 'Antécédents familiaux' },
    { cle: 'antecedentsGyneco', libelle: 'Antécédents gynéco-obstétricaux', aide: 'Gestité, parité, grossesses, contraception…', femme: true },
    { cle: 'modeDeVie', libelle: 'Mode de vie', aide: 'Tabac, alcool, activité…' },
  ];

  let allergie = $state(null);
  const gravites = { legere: 'Légère', moderee: 'Modérée', severe: 'Sévère' };
  async function ajouterAllergie(ev) {
    ev.preventDefault();
    if (await agir(() => api.patients.ajouterAllergie(id, allergie), 'Allergie notée.')) allergie = null;
  }

  // ---------- Constantes ----------
  const champsConstantes = [
    { cle: 'temperature', libelle: 'Température', unite: '°C', exemple: '37,2' },
    { cle: 'tensionSystolique', libelle: 'Tension (haute)', unite: 'mmHg', exemple: '120' },
    { cle: 'tensionDiastolique', libelle: 'Tension (basse)', unite: 'mmHg', exemple: '80' },
    { cle: 'pouls', libelle: 'Pouls', unite: '/min', exemple: '72' },
    { cle: 'frequenceResp', libelle: 'Fréquence respiratoire', unite: '/min', exemple: '16' },
    { cle: 'spo2', libelle: 'SpO₂', unite: '%', exemple: '98' },
    { cle: 'glycemie', libelle: 'Glycémie', unite: 'g/L', exemple: '0,95' },
    { cle: 'poids', libelle: 'Poids', unite: 'kg', exemple: '68' },
    { cle: 'taille', libelle: 'Taille', unite: 'cm', exemple: '165' },
    { cle: 'perimetreCranien', libelle: 'Périmètre crânien', unite: 'cm', exemple: '' },
    { cle: 'perimetreAbdominal', libelle: 'Périmètre abdominal', unite: 'cm', exemple: '' },
  ];
  const saisieVide = () => Object.fromEntries(champsConstantes.map((c) => [c.cle, '']));
  let saisie = $state(saisieVide());
  let erreurSaisie = $state('');

  async function enregistrerConstantes(ev) {
    ev.preventDefault();
    erreurSaisie = '';
    const valeurs = {};
    for (const c of champsConstantes) {
      const brut = String(saisie[c.cle]).trim().replace(',', '.');
      if (brut === '') continue;
      const n = Number(brut);
      if (!Number.isFinite(n)) {
        erreurSaisie = `${c.libelle} : écrivez seulement un nombre (par exemple ${c.exemple || '12'}).`;
        return;
      }
      valeurs[c.cle] = n;
    }
    if (await agir(() => api.patients.constantes(id, valeurs), 'Constantes vitales enregistrées.')) saisie = saisieVide();
  }

  let historique = $derived([...(m?.constantes ?? [])].reverse()); // la plus récente d'abord
  let adulte = $derived(d && (d.age < 0 || d.age >= 18));
  const fmt = (v) => (v == null ? '' : String(v).replace('.', ','));
  const sens = { bas: '↓', haut: '↑' };

  // ---------- Documents ----------
  let fichier = $state(null);
  let description = $state('');
  let champFichier = $state();
  async function envoyerDocument(ev) {
    ev.preventDefault();
    if (!fichier) return;
    if (fichier.size > 5 * 1024 * 1024) {
      erreurAction = 'Le fichier est trop lourd : 5 Mo au maximum.';
      return;
    }
    if (await agir(() => api.patients.ajouterDocument(id, fichier, description), 'Document joint.')) {
      fichier = null;
      description = '';
      champFichier.value = '';
    }
  }
  let documentsVisibles = $derived(m?.documents ?? []);
</script>

{#if erreur}
  <div class="carte refus">
    <h1>{erreur.statut === 404 ? 'Dossier introuvable' : 'Erreur'}</h1>
    <p>{erreur.message}</p>
    <a href="#/module/patients">Retour à la liste des patients</a>
  </div>
{:else if d}
  <a class="retour petit" href="#/module/patients">← Tous les patients</a>

  <header class="bandeau-patient carte">
    <div class="pile" style="gap:0.3rem">
      <div class="rangee">
        <h1>{d.nomComplet}</h1>
        {#if !p.actif}<span class="puce inactif">Dossier désactivé</span>{/if}
      </div>
      <p class="infos-patient">
        <span class="mono">{p.numero}</span>
        {#if p.ancienNumero}<span>Ancien n° <span class="mono">{p.ancienNumero}</span></span>{/if}
        <span>{p.sexe === 'F' ? 'Femme' : 'Homme'}, {age(d.age)}</span>
        {#if p.dateNaissance}<span>Né{p.sexe === 'F' ? 'e' : ''} le {date(p.dateNaissance)}</span>{/if}
        {#if p.telephone1}<span class="mono">{p.telephone1}</span>{/if}
        {#if d.origine}<span>Dossier créé à {d.origine}</span>{/if}
      </p>
      {#if d.rendezVous?.length}
        {@const r = d.rendezVous[0]}
        <p class="prochains-rdv">
          Prochain rendez-vous : <strong>{jourLong(r.debut.slice(0, 10))} à {heure(r.debut)}</strong>{r.medecin ? ` avec ${r.medecin}` : r.service ? `, ${r.service}` : ''}{d.rendezVous.length > 1 ? ` (et ${d.rendezVous.length - 1} autre${d.rendezVous.length > 2 ? 's' : ''})` : ''}
        </p>
      {/if}
    </div>
    <div class="pile" style="gap:0.4rem;justify-items:end">
      {#if pecActuelle?.organismeId}
        <span class="puce conventionne">{pecActuelle.organisme} · {pecActuelle.tauxPriseEnCharge} %</span>
      {:else}
        <span class="puce inactif">Privé</span>
      {/if}
      {#if m?.infos.groupeSanguin}<span class="puce groupe">Groupe {m.infos.groupeSanguin}</span>{/if}
    </div>
  </header>

  {#if allergiesActives.length}
    <div class="bandeau-allergies" role="alert">
      <strong>Allergies :</strong>
      {#each allergiesActives as a, i (a.id)}
        <span class:severe={a.gravite === 'severe'}>{a.substance}{a.gravite === 'severe' ? ' (sévère)' : ''}{a.site ? ` (noté à ${a.site})` : ''}</span>{i < allergiesActives.length - 1 ? ', ' : ''}
      {/each}
    </div>
  {/if}

  <div class="onglets" role="tablist">
    {#each onglets as o (o.id)}
      <button role="tab" aria-selected={onglet === o.id} class:actif={onglet === o.id} onclick={() => changerOnglet(o.id)}>{o.titre}</button>
    {/each}
  </div>

  {#if message}<p class="succes" role="status">{message}</p>{/if}
  {#if erreurAction}<p class="alerte" role="alert">{erreurAction}</p>{/if}

  <!-- ===== Constantes ===== -->
  {#if onglet === 'constantes' && m}
    {#if d.droits.saisitConstantes}
      <form class="panneau" onsubmit={enregistrerConstantes}>
        <div class="entete">
          <h2>Nouvelle prise de constantes vitales</h2>
          <span class="petit">Remplissez seulement ce qui a été mesuré. La date et l'heure sont ajoutées toutes seules.</span>
        </div>
        {#if erreurSaisie}<p class="alerte" role="alert">{erreurSaisie}</p>{/if}
        <div class="grille-constantes">
          {#each champsConstantes as c (c.cle)}
            <label class="champ">
              {c.libelle}
              <span class="avec-unite">
                <input id="cst-{c.cle}" inputmode="decimal" autocomplete="off" placeholder={c.exemple} bind:value={saisie[c.cle]} />
                <span class="unite">{c.unite}</span>
              </span>
            </label>
          {/each}
        </div>
        <div><button type="submit" disabled={envoi}>{envoi ? 'Enregistrement…' : 'Enregistrer les constantes vitales'}</button></div>
      </form>
    {/if}

    {#if historique.length}
      {#if !adulte}
        <p class="info">Patient de moins de 18 ans : la tension, le pouls, la respiration et l'IMC ne sont pas comparés aux normes de l'adulte.</p>
      {/if}
      <div class="grille-courbes">
        <Courbe titre="Température" unite="°C" mesures={m.constantes} series={[{ cle: 'temperature', libelle: 'Température' }]} norme={{ bas: 36, haut: 38 }} />
        <Courbe
          titre="Tension artérielle"
          unite="mmHg"
          mesures={m.constantes}
          series={[{ cle: 'tensionSystolique', libelle: 'Haute (systolique)' }, { cle: 'tensionDiastolique', libelle: 'Basse (diastolique)' }]}
        />
        <Courbe titre="Pouls" unite="/min" mesures={m.constantes} series={[{ cle: 'pouls', libelle: 'Pouls' }]} norme={adulte ? { bas: 60, haut: 100 } : null} />
        <Courbe titre="SpO₂" unite="%" mesures={m.constantes} series={[{ cle: 'spo2', libelle: 'SpO₂' }]} norme={{ bas: 95, haut: 100 }} />
        <Courbe titre="Glycémie" unite="g/L" mesures={m.constantes} series={[{ cle: 'glycemie', libelle: 'Glycémie' }]} norme={{ bas: 0.7, haut: 1.26 }} />
        <Courbe titre="Poids" unite="kg" mesures={m.constantes} series={[{ cle: 'poids', libelle: 'Poids' }]} />
      </div>

      <h2>Toutes les prises</h2>
      <div class="tableau">
        <table class="table-constantes">
          <thead>
            <tr>
              <th>Date</th><th class="nombre">T °C</th><th class="nombre">TA mmHg</th><th class="nombre">Pouls</th>
              <th class="nombre">FR</th><th class="nombre">SpO₂</th><th class="nombre">Glyc. g/L</th><th class="nombre">Poids</th>
              <th class="nombre">Taille</th><th class="nombre">IMC</th><th>Par</th>
            </tr>
          </thead>
          <tbody>
            {#each historique as c (c.id)}
              {@const an = c.anomalies ?? {}}
              {@const ta = an.tensionSystolique || an.tensionDiastolique}
              <tr>
                <td class="mono">{dateHeure(c.priseLe)}</td>
                {#each ['temperature'] as k (k)}<td class="nombre {an[k] ?? ''}">{fmt(c[k])} {sens[an[k]] ?? ''}</td>{/each}
                <td class="nombre {ta ?? ''}">
                  {#if c.tensionSystolique != null}{fmt(c.tensionSystolique)}/{fmt(c.tensionDiastolique)} {sens[ta] ?? ''}{/if}
                </td>
                {#each ['pouls', 'frequenceResp', 'spo2', 'glycemie', 'poids', 'taille', 'imc'] as k (k)}
                  <td class="nombre {an[k] ?? ''}">{fmt(c[k])} {sens[an[k]] ?? ''}</td>
                {/each}
                <td class="petit">{c.saisiPar}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <p class="petit">En rouge : hors des normes (↑ trop haut, ↓ trop bas). Survolez un point d'une courbe pour voir sa valeur.</p>
    {:else}
      <div class="carte vide">Aucune constante saisie pour ce patient.</div>
    {/if}
  {/if}

  <!-- ===== Antécédents et allergies ===== -->
  {#if onglet === 'medical' && m && infos}
    <div class="deux-colonnes">
      <form class="carte pile" onsubmit={enregistrerInfos}>
        <div class="entete">
          <h2>Antécédents</h2>
          {#if m.infos.modifieLe}<span class="petit">Modifié le {dateHeure(m.infos.modifieLe)} par {m.infos.modifiePar}</span>{/if}
        </div>
        {#if !d.droits.modifieMedical}<p class="info">Seul un médecin peut modifier cette partie.</p>{/if}
        <fieldset class="pile sans-cadre" disabled={!d.droits.modifieMedical}>
          <div class="grille-champs">
            <label class="champ">
              Groupe sanguin
              <select id="med-groupe" bind:value={infos.groupeSanguin}>
                <option value="">Inconnu</option>
                {#each d.listes.groupesSanguins as g (g)}<option value={g}>{g}</option>{/each}
              </select>
            </label>
            <label class="champ">
              Électrophorèse de l'hémoglobine
              <select id="med-electro" bind:value={infos.electrophorese}>
                <option value="">Inconnue</option>
                {#each d.listes.electrophoreses as g (g)}<option value={g}>{g}</option>{/each}
              </select>
            </label>
            <label class="champ">Médecin traitant <input id="med-traitant" bind:value={infos.medecinTraitant} /></label>
          </div>
          {#each antecedents.filter((a) => !a.femme || p.sexe === 'F') as a (a.cle)}
            <label class="champ">
              {a.libelle}
              <textarea id="med-{a.cle}" rows="3" bind:value={infos[a.cle]}></textarea>
              {#if a.aide}<span class="aide">{a.aide}</span>{/if}
            </label>
          {/each}
          {#if d.droits.modifieMedical}<div><button type="submit" disabled={envoi}>Enregistrer les antécédents</button></div>{/if}
        </fieldset>
      </form>

      <section class="carte pile">
        <div class="entete">
          <h2>Allergies</h2>
          {#if d.droits.saisitConstantes && !allergie}
            <button class="secondaire petit-bouton" onclick={() => (allergie = { substance: '', reaction: '', gravite: 'moderee' })}>Noter une allergie</button>
          {/if}
        </div>
        {#if allergie}
          <form class="pile" onsubmit={ajouterAllergie}>
            <label class="champ">Substance ou médicament <input id="all-substance" bind:value={allergie.substance} required placeholder="Pénicilline, arachide, iode…" /></label>
            <label class="champ">Réaction <input id="all-reaction" bind:value={allergie.reaction} placeholder="Urticaire, œdème, choc…" /></label>
            <fieldset class="champ sans-cadre">
              <legend>Gravité</legend>
              <div class="rangee">
                {#each Object.entries(gravites) as [v, l] (v)}
                  <label class="case"><input type="radio" name="all-gravite" value={v} bind:group={allergie.gravite} /> {l}</label>
                {/each}
              </div>
            </fieldset>
            <div class="rangee">
              <button type="submit" disabled={envoi}>Enregistrer</button>
              <button type="button" class="discret" onclick={() => (allergie = null)}>Annuler</button>
            </div>
          </form>
        {/if}
        <ul class="liste-simple">
          {#each m.allergies as a (a.id)}
            <li class:inactive={!a.actif}>
              <div>
                <strong class:texte-critique={a.actif && a.gravite === 'severe'}>{a.substance}</strong>
                <span class="puce gravite-{a.gravite}">{gravites[a.gravite]}</span>
                {#if !a.actif}<span class="puce inactif">Retirée</span>{/if}
              </div>
              {#if a.reaction}<span class="petit">{a.reaction}</span>{/if}
              <span class="petit">Notée le {date(a.creeLe)} par {a.creePar}</span>
              {#if d.droits.saisitConstantes}
                <div>
                  <button class="discret petit-bouton" onclick={() => agir(() => api.patients.activerAllergie(id, a.id, !a.actif), a.actif ? 'Allergie retirée.' : 'Allergie rétablie.')}>
                    {a.actif ? 'Retirer (notée par erreur)' : 'Rétablir'}
                  </button>
                </div>
              {/if}
            </li>
          {:else}
            <li class="petit">Aucune allergie connue.</li>
          {/each}
        </ul>
      </section>
    </div>
  {/if}

  <!-- ===== Consultations ===== -->
  {#if onglet === 'consultations' && m}
    {#if d.droits.modifieMedical && p.actif}
      <div><button onclick={nouvelleConsultation}>Consulter ce patient</button></div>
    {/if}
    <div class="tableau">
      <table>
        <thead><tr><th>Date</th><th>Médecin</th><th>Plainte</th><th>Diagnostic principal</th><th></th></tr></thead>
        <tbody>
          {#each m.consultations as c (c.id)}
            <tr>
              <td class="mono petit">{dateHeure(c.commenceLe)}</td>
              <td>{c.medecin}</td>
              <td>{c.plainte || '—'}</td>
              <td>{#if c.code}<span class="mono code-cim">{c.code}</span>&nbsp;{/if}{c.diagnostic || '—'}</td>
              <td class="actions">
                {#if c.statut === 'ouverte'}<span class="puce info">En cours</span>{/if}
                {#if d.droits.modifieMedical}<a class="petit" href="#/module/consultations/{c.id}">Ouvrir</a>{/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="5" class="vide">Aucune consultation pour l'instant.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}

  <!-- ===== Résultats d'examens ===== -->
  {#if onglet === 'examens'}
    {#if !examens}
      <p>Chargement…</p>
    {:else}
      {#each examens as e (e.analyseId)}
        <section class="carte pile" style="gap:0.6rem">
          <div class="entete">
            <div class="pile">
              <h2 style="font-size:1.1rem">
                <span class="puce {e.type === 'labo' ? 'info' : 'imagerie'}">{e.type === 'labo' ? 'Labo' : 'Imagerie'}</span>
                {e.libelle}
              </h2>
              <p class="petit" style="margin:0">
                Rendu le {dateHeure(e.valideLe)} · demandé par {e.medecin} · <span class="mono">{e.numero}</span>
              </p>
            </div>
            <a class="petit" href="#/module/consultations/{e.consultationId}">Voir la consultation</a>
          </div>
          <ResultatsExamen rendu={e} type={e.type} urlImage={(im) => `/api/patients/${id}/documents/${im.id}`} />
        </section>
      {:else}
        <p class="carte vide">Aucun résultat d'examen pour l'instant. Ils s'affichent ici dès que le laboratoire les valide.</p>
      {/each}
    {/if}
  {/if}

  <!-- ===== Autres sites du groupe ===== -->
  {#if onglet === 'groupe'}
    <p class="petit">Ce que les autres sites du groupe ont noté dans ce dossier, en lecture seule. Chaque site garde sa caisse et sa pharmacie.</p>
    {#each groupe as s (s.code)}
      <section class="carte pile" style="gap:0.9rem">
        <h2 style="margin:0">{s.nom}{s.marque ? ` (${s.marque})` : ''}</h2>
        {#if nbGroupe(s) === 0 && !s.constantes.length && !s.allergies.length}
          <p class="petit" style="margin:0">Rien de noté dans ce site pour l'instant.</p>
        {/if}

        {#if s.consultations.length}
          <h3 style="margin:0">Consultations</h3>
          <div class="tableau">
            <table>
              <thead><tr><th>Date</th><th>Médecin</th><th>Plainte</th><th>Diagnostics</th><th>Ordonnance</th></tr></thead>
              <tbody>
                {#each s.consultations as c, i (i)}
                  <tr>
                    <td class="mono petit">{dateHeure(c.date)}{#if c.enCours}<br /><span class="puce info">En cours</span>{/if}</td>
                    <td>{c.medecin || '—'}</td>
                    <td>{c.plainte || '—'}{#if c.conduite}<br /><span class="petit">{c.conduite}</span>{/if}</td>
                    <td>
                      {#each c.diagnostics as dg, j (j)}
                        <div class:petit={!dg.principal}>{#if dg.code}<span class="mono code-cim">{dg.code}</span>&nbsp;{/if}{dg.libelle}</div>
                      {:else}—{/each}
                    </td>
                    <td>
                      {#each c.ordonnance as l, j (j)}
                        <div>{l.libelle}{#if l.posologie || l.duree}<span class="petit">&nbsp;· {[l.posologie, l.duree].filter(Boolean).join(', ')}</span>{/if}</div>
                      {:else}—{/each}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}

        {#if s.examens.length}
          <h3 style="margin:0">Résultats d'examens</h3>
          {#each s.examens as e (e.numero)}
            <div class="pile" style="gap:0.3rem">
              <p style="margin:0">
                <span class="puce {e.type === 'labo' ? 'info' : 'imagerie'}">{e.type === 'labo' ? 'Labo' : 'Imagerie'}</span>
                <strong>{e.libelle}</strong> <span class="petit">rendu le {dateHeure(e.valideLe)} · <span class="mono">{e.numero}</span></span>
              </p>
              <ResultatsExamen rendu={e} type={e.type} />
            </div>
          {/each}
        {/if}

        {#if s.sejours.length}
          <h3 style="margin:0">Hospitalisations</h3>
          <ul class="pile" style="gap:0.4rem;margin:0;padding-left:1.1rem">
            {#each s.sejours as se (se.numero)}
              <li>
                <span class="mono">{se.numero}</span> · {se.service || 'Service ?'} · admis le {date(se.admisLe.slice(0, 10))}{se.sortiLe ? `, sorti le ${date(se.sortiLe.slice(0, 10))}${se.modeSortie ? ` (${modesSortie[se.modeSortie] ?? se.modeSortie})` : ''}` : ', toujours hospitalisé'}
                {#if se.motif}<br /><span class="petit">{se.motif}</span>{/if}
                {#each se.operations as o, j (j)}<br /><span class="petit">Opération le {date(o.date)} : {o.acte}</span>{/each}
              </li>
            {/each}
          </ul>
        {/if}

        {#if s.constantes.length}
          <h3 style="margin:0">Dernières constantes vitales</h3>
          {#each s.constantes.slice(0, 1) as c (c.priseLe)}
            <p style="margin:0">
              <span class="petit">{dateHeure(c.priseLe)} :</span>
              {Object.entries(c.valeurs).map(([k, v]) => `${libellesConstantes[k]?.[0] ?? k} ${v} ${libellesConstantes[k]?.[1] ?? ''}`).join(' · ')}
            </p>
          {/each}
        {/if}
      </section>
    {/each}
  {/if}

  <!-- ===== Documents ===== -->
  {#if onglet === 'documents' && m}
    <form class="panneau" onsubmit={envoyerDocument}>
      <h2>Joindre un document</h2>
      <div class="grille-champs">
        <label class="champ">
          Fichier
          <input id="doc-fichier" type="file" accept="application/pdf,image/png,image/jpeg,image/webp" bind:this={champFichier} onchange={(e) => (fichier = e.currentTarget.files[0] ?? null)} />
          <span class="aide">PDF ou photo (PNG, JPEG, WebP), 5 Mo au maximum.</span>
        </label>
        <label class="champ">Description <input id="doc-description" bind:value={description} placeholder="Résultat d'échographie, lettre de référence…" /></label>
      </div>
      <div><button type="submit" disabled={!fichier || envoi}>{envoi ? 'Envoi…' : 'Joindre'}</button></div>
    </form>
    <div class="tableau">
      <table>
        <thead><tr><th>Document</th><th>Description</th><th>Ajouté</th><th class="nombre">Taille</th><th></th></tr></thead>
        <tbody>
          {#each documentsVisibles as doc (doc.id)}
            <tr class:inactive={!doc.actif}>
              <td>
                <a href="/api/patients/{id}/documents/{doc.id}" target="_blank" rel="noopener">{doc.nomFichier}</a>
                {#if !doc.actif}<span class="puce inactif">Retiré</span>{/if}
              </td>
              <td>{doc.description || '—'}</td>
              <td class="petit">{dateHeure(doc.creeLe)} · {doc.creePar}</td>
              <td class="nombre">{taille(doc.taille)}</td>
              <td class="actions">
                <button class="discret petit-bouton" onclick={() => agir(() => api.patients.activerDocument(id, doc.id, !doc.actif), doc.actif ? 'Document retiré.' : 'Document rétabli.')}>
                  {doc.actif ? 'Retirer' : 'Rétablir'}
                </button>
              </td>
            </tr>
          {:else}
            <tr><td colspan="5" class="vide">Aucun document joint.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}

  <!-- ===== Identité ===== -->
  {#if onglet === 'identite'}
    {#if edition}
      <form class="panneau" onsubmit={enregistrerIdentite}>
        <h2>Modifier l'identité</h2>
        <FormulaireIdentite bind:identite={edition} etatsCivils={d.listes.etatsCivils} prefixe="modif" ouvert />
        <div class="rangee">
          <button type="submit" disabled={envoi}>Enregistrer</button>
          <button type="button" class="discret" onclick={() => (edition = null)}>Annuler</button>
        </div>
      </form>
    {:else}
      <section class="carte pile">
        <div class="entete">
          <h2>Identité</h2>
          <button class="secondaire petit-bouton" onclick={modifierIdentite}>Modifier</button>
        </div>
        <dl class="fiche">
          {#each [
            ['Nom', p.nom], ['Post-nom', p.postNom], ['Prénom', p.prenom],
            ['Date de naissance', p.dateNaissance ? date(p.dateNaissance) : ''], ['Lieu de naissance', p.lieuNaissance],
            ['Nationalité', p.nationalite], ['État civil', p.etatCivil], ['Profession', p.profession],
            ['Téléphones', [p.telephone1, p.telephone2, p.telephone3].filter(Boolean).join(' · ')], ['E-mail', p.email],
            ['Adresse', [p.adresse, p.commune, p.ville].filter(Boolean).join(', ')],
            ['Personne à prévenir', [p.contactNom, p.contactTelephone].filter(Boolean).join(' · ')], ['Autre n° de dossier', p.numeroFosa],
          ] as [libelle, valeur] (libelle)}
            <div><dt class="etiquette">{libelle}</dt><dd>{valeur || '—'}</dd></div>
          {/each}
        </dl>
        <p class="petit">Dossier ouvert le {dateHeure(p.creeLe)} par {p.creePar}.</p>
      </section>
      <section class="carte pile">
        <h3>{p.actif ? 'Désactiver ce dossier' : 'Réactiver ce dossier'}</h3>
        <p class="petit">
          {p.actif
            ? "Pour un doublon ou un dossier ouvert par erreur. Rien n'est effacé : le dossier est seulement caché des recherches."
            : 'Le dossier réapparaîtra dans les recherches.'}
        </p>
        {#if p.actif && !confirmerDesactivation}
          <div><button class="danger petit-bouton" onclick={() => (confirmerDesactivation = true)}>Désactiver…</button></div>
        {:else if p.actif}
          <div class="rangee">
            <span>Vraiment désactiver le dossier {p.numero} ?</span>
            <button class="danger petit-bouton" onclick={() => agir(() => api.patients.activer(id, false), 'Dossier désactivé.').then(() => (confirmerDesactivation = false))}>Oui, désactiver</button>
            <button class="discret petit-bouton" onclick={() => (confirmerDesactivation = false)}>Non</button>
          </div>
        {:else}
          <div><button class="secondaire petit-bouton" onclick={() => agir(() => api.patients.activer(id, true), 'Dossier réactivé.')}>Réactiver</button></div>
        {/if}
      </section>
    {/if}
  {/if}

  <!-- ===== Espace patient ===== -->
  {#if onglet === 'espace'}
    <section class="carte pile">
      <div class="entete">
        <h2>Espace patient</h2>
        {#if espace?.acces?.actif}<span class="puce actif">Accès ouvert</span>{:else if espace}<span class="puce inactif">Pas d'accès</span>{/if}
      </div>
      <p>
        Sur son téléphone, le patient voit ses rendez-vous, ses résultats validés, ses ordonnances et ses factures.
        Il ne peut rien modifier. Pour entrer, il lui faut son numéro de dossier et un code d'accès, imprimés sur une fiche à lui remettre.
      </p>
      {#if espace}
        {#if espace.acces?.actif}
          <p>Code donné le {dateHeure(espace.acces.creeLe)} par {espace.acces.creePar}.</p>
          {#if confirmerCode}
            <div class="rangee">
              <span>L'ancien code ne marchera plus. Continuer ?</span>
              <button class="petit-bouton" onclick={imprimerFiche}>Oui, nouveau code</button>
              <button class="discret petit-bouton" onclick={() => (confirmerCode = false)}>Non</button>
            </div>
          {:else if confirmerRetrait}
            <div class="rangee">
              <span>Le patient ne pourra plus ouvrir son espace. Retirer l'accès ?</span>
              <button class="danger petit-bouton" disabled={envoi} onclick={retirerAcces}>Oui, retirer</button>
              <button class="discret petit-bouton" onclick={() => (confirmerRetrait = false)}>Non</button>
            </div>
          {:else}
            <div class="rangee">
              <button class="secondaire petit-bouton" onclick={() => (confirmerCode = true)}>Code perdu : imprimer un nouveau code</button>
              <button class="discret petit-bouton" onclick={() => (confirmerRetrait = true)}>Retirer l'accès…</button>
            </div>
          {/if}
        {:else}
          {#if espace.acces}<p class="petit">Accès retiré le {dateHeure(espace.acces.retireLe)} par {espace.acces.retirePar}.</p>{/if}
          <div>
            <button disabled={!p.actif} onclick={imprimerFiche}>{espace.acces ? "Rouvrir l'accès et imprimer la fiche" : "Créer l'accès et imprimer la fiche"}</button>
          </div>
          {#if !p.actif}<p class="petit">Ce dossier est désactivé : réactivez-le d'abord (onglet Identité).</p>{/if}
        {/if}
        <div class="adresses-espace">
          <div><span class="etiquette">Dans la clinique (Wi-Fi)</span><span class="mono">{espace.adresseLocale || location.origin}/#/patient</span></div>
          {#if espace.adresseEnLigne}
            <div><span class="etiquette">Sur internet</span><span class="mono">{espace.adresseEnLigne}/#/patient/{espace.codeClinique}</span></div>
          {:else}
            <p class="petit">La clinique n'est pas encore reliée au serveur en ligne : l'espace marche seulement dans la clinique.</p>
          {/if}
        </div>
      {/if}
    </section>
  {/if}

  <!-- ===== Prise en charge ===== -->
  {#if onglet === 'prise-en-charge'}
    <section class="carte pile">
      <div class="entete">
        <h2>Qui paie ?</h2>
        {#if !pec}<button class="secondaire petit-bouton" onclick={ouvrirPec}>Changer</button>{/if}
      </div>
      {#if pec}
        <form class="pile" onsubmit={enregistrerPec}>
          <label class="champ">
            Prise en charge
            <select id="pec-organisme" bind:value={pec.organismeId}>
              <option value={null}>Privé : le patient paie lui-même</option>
              {#each d.organismes as o (o.id)}<option value={o.id}>{o.nom} ({o.tauxPriseEnCharge} %)</option>{/each}
            </select>
            {#if !d.organismes.length}<span class="aide">Aucun organisme conventionné : le directeur les ajoute dans les paramètres.</span>{/if}
          </label>
          {#if pec.organismeId}
            <label class="champ">Matricule ou numéro d'adhérent <input id="pec-matricule" bind:value={pec.matricule} /></label>
          {/if}
          <div class="rangee">
            <button type="submit" disabled={envoi}>Enregistrer</button>
            <button type="button" class="discret" onclick={() => (pec = null)}>Annuler</button>
          </div>
        </form>
      {:else if pecActuelle?.organismeId}
        <p>
          <strong>{pecActuelle.organisme}</strong> prend en charge <strong>{pecActuelle.tauxPriseEnCharge} %</strong> des soins ; le patient paie le reste.
          {#if pecActuelle.matricule}Matricule <span class="mono">{pecActuelle.matricule}</span>.{/if}
        </p>
      {:else}
        <p>Patient <strong>privé</strong> : il paie lui-même ses soins.</p>
      {/if}
    </section>
    <h3>Historique</h3>
    <div class="tableau">
      <table>
        <thead><tr><th>Depuis le</th><th>Prise en charge</th><th>Matricule</th><th>Enregistré par</th></tr></thead>
        <tbody>
          {#each d.prisesEnCharge as h (h.id)}
            <tr>
              <td class="mono">{dateHeure(h.depuis)}</td>
              <td>{h.organismeId ? `${h.organisme} (${h.tauxPriseEnCharge} %)` : 'Privé'}</td>
              <td class="mono">{h.matricule || '—'}</td>
              <td>{h.enregistrePar}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
{/if}
