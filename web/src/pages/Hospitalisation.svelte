<script>
  import { onMount } from 'svelte';
  import { api, age, date, dateHeure } from '../lib/api.js';
  import ChoixPatient from '../lib/ChoixPatient.svelte';

  // Module d'hospitalisation : la carte des lits par service, avec leur
  // état, et les actions sur un lit choisi (admettre, transférer, sortie,
  // réserver, remettre libre après nettoyage). Les sorties récentes sont
  // dans le second onglet.
  let { sous = '', onSessionPerdue } = $props();

  const onglets = [
    { id: '', titre: 'Carte des lits' },
    { id: 'sorties', titre: 'Sorties récentes' },
  ];
  let onglet = $derived(onglets.some((o) => o.id === sous) ? sous : '');

  let t = $state(null); // { lits, termines, medecins, modesSortie, medecin, moiId }
  let erreur = $state('');
  let message = $state('');
  let filtre = $state('');
  let choisiId = $state(null);
  let action = $state(''); // admission, transfert, sortie, reservation
  let envoi = $state(false);
  let erreurAction = $state('');
  let parcours = $state(null);

  // Formulaires
  let admission = $state({ patient: null, medecinId: null, motif: '' });
  let transfert = $state({ litId: null, motif: '' });
  let sortie = $state({ mode: '', note: '' });
  let reservation = $state('');

  onMount(() => {
    charger();
    // La carte se tient à jour toute seule : un autre poste peut admettre.
    const minuteur = setInterval(() => {
      if (!action) charger();
    }, 30000);
    return () => clearInterval(minuteur);
  });

  async function charger() {
    try {
      t = await api.hospitalisation.carte();
      erreur = '';
    } catch (e) {
      gerer(e);
    }
  }

  function gerer(e) {
    if (e.statut === 401) onSessionPerdue(e.message);
    else erreur = e.message;
  }

  const etats = [
    { id: 'libre', titre: 'Libres', aide: 'Prêts à accueillir' },
    { id: 'occupe', titre: 'Occupés', aide: 'Patients hospitalisés' },
    { id: 'nettoyage', titre: 'En nettoyage', aide: 'À remettre libres' },
    { id: 'reserve', titre: 'Réservés', aide: 'Patient attendu' },
  ];
  const libelleEtat = { libre: 'Libre', occupe: 'Occupé', nettoyage: 'En nettoyage', reserve: 'Réservé' };

  let compteurs = $derived(Object.fromEntries(etats.map((e) => [e.id, t?.lits.filter((l) => l.statut === e.id).length ?? 0])));
  let aNettoyer = $derived(t?.lits.filter((l) => l.statut === 'nettoyage') ?? []);

  // Lits regroupés par service, en gardant l'ordre du serveur.
  let services = $derived.by(() => {
    const groupes = [];
    for (const l of t?.lits ?? []) {
      let g = groupes.find((x) => x.id === l.serviceId);
      if (!g) groupes.push((g = { id: l.serviceId, nom: l.service, lits: [], occupes: 0 }));
      g.lits.push(l);
      if (l.statut === 'occupe') g.occupes++;
    }
    return groupes;
  });

  let choisi = $derived(t?.lits.find((l) => l.id === choisiId) ?? null);
  let litsLibres = $derived(t?.lits.filter((l) => (l.statut === 'libre' || l.statut === 'reserve') && l.id !== choisiId) ?? []);
  const libelleMode = (m) => t?.modesSortie.find((x) => x.valeur === m)?.libelle ?? m;

  function choisir(l) {
    if (choisiId === l.id) {
      fermer();
      return;
    }
    choisiId = l.id;
    action = '';
    erreurAction = message = '';
    parcours = null;
    if (l.sejour) {
      api.hospitalisation
        .sejour(l.sejour.id)
        .then((r) => {
          if (choisiId === l.id) parcours = r.parcours;
        })
        .catch(gerer);
    }
  }

  function fermer() {
    choisiId = null;
    action = '';
    erreurAction = '';
    parcours = null;
  }

  function ouvrir(a) {
    erreurAction = message = '';
    action = a;
    if (a === 'admission') admission = { patient: null, medecinId: t.medecin ? t.moiId : t.medecins[0]?.id ?? null, motif: '' };
    if (a === 'transfert') transfert = { litId: litsLibres[0]?.id ?? null, motif: '' };
    if (a === 'sortie') sortie = { mode: '', note: '' };
    if (a === 'reservation') reservation = '';
  }

  // executer lance une action, puis recharge la carte et affiche le message.
  async function executer(ev, appel, texte) {
    ev?.preventDefault();
    erreurAction = '';
    envoi = true;
    try {
      await appel();
      message = texte;
      fermer();
      await charger();
    } catch (e) {
      if (e.statut === 401) onSessionPerdue(e.message);
      else erreurAction = e.message;
    } finally {
      envoi = false;
    }
  }

  const admettre = (ev) => {
    if (!admission.patient) {
      ev.preventDefault();
      erreurAction = 'Choisissez le patient à hospitaliser.';
      return;
    }
    const nom = admission.patient.nomComplet;
    executer(
      ev,
      () => api.hospitalisation.admettre({ patientId: admission.patient.id, litId: choisi.id, medecinId: Number(admission.medecinId), motif: admission.motif }),
      `${nom} est hospitalisé(e) dans le lit ${choisi.nom}.`,
    );
  };
  const transferer = (ev) => {
    const vers = t.lits.find((l) => l.id === Number(transfert.litId));
    executer(ev, () => api.hospitalisation.transferer(choisi.sejour.id, Number(transfert.litId), transfert.motif),
      `${choisi.sejour.patient.nomComplet} est transféré(e) dans le lit ${vers?.nom}. Le lit ${choisi.nom} passe en nettoyage.`);
  };
  const sortir = (ev) =>
    executer(ev, () => api.hospitalisation.sortie(choisi.sejour.id, sortie.mode, sortie.note),
      `Sortie de ${choisi.sejour.patient.nomComplet} enregistrée. Le lit ${choisi.nom} passe en nettoyage.`);
  const reserver = (ev) =>
    executer(ev, () => api.hospitalisation.etatLit(choisi.id, 'reserve', reservation), `Le lit ${choisi.nom} est réservé.`);
  const liberer = (l) =>
    executer(null, () => api.hospitalisation.etatLit(l.id, 'libre', ''), `Le lit ${l.nom} est de nouveau libre.`);

  const jours = (n) => (n > 1 ? `${n} jours` : '1 jour');
</script>

<nav class="onglets onglets-liens" aria-label="Pages de l'hospitalisation">
  {#each onglets as o (o.id)}
    <a href="#/module/hospitalisation{o.id ? '/' + o.id : ''}" class:actif={onglet === o.id} aria-current={onglet === o.id ? 'page' : undefined}>{o.titre}</a>
  {/each}
</nav>

{#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}

{#if !t}
  {#if !erreur}<p>Chargement…</p>{/if}
{:else if onglet === 'sorties'}
  <section class="pile">
    <h2>Sorties récentes <span class="compte">{t.termines.length}</span></h2>
    <div class="tableau">
      <table>
        <thead><tr><th>N° séjour</th><th>Patient</th><th>Dernier lit</th><th>Entrée</th><th>Sortie</th><th class="nombre">Durée</th><th>Mode de sortie</th></tr></thead>
        <tbody>
          {#each t.termines as s (s.id)}
            <tr>
              <td class="mono"><a href="#/module/hospitalisation/{s.id}">{s.numero}</a></td>
              <td><a href="#/module/patients/{s.patient.id}"><strong>{s.patient.nomComplet}</strong></a><br /><span class="mono petit">{s.patient.numero}</span></td>
              <td>{s.lit}<br /><span class="petit">{s.service}</span></td>
              <td>{date(s.admisLe)}</td>
              <td>{date(s.sortiLe)}</td>
              <td class="nombre">{jours(s.jours)}</td>
              <td><span class="puce sortie-{s.modeSortie}">{libelleMode(s.modeSortie)}</span>{#if s.noteSortie}<br /><span class="petit">{s.noteSortie}</span>{/if}</td>
            </tr>
          {:else}
            <tr><td colspan="7" class="vide">Aucune sortie pour l'instant.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>
{:else if t.lits.length === 0}
  <div class="carte pile">
    <h2>Aucun lit pour l'instant</h2>
    <p>Le directeur déclare les lits de la clinique dans <strong>Paramètres de la clinique › Lits</strong>. Ils apparaîtront ici, regroupés par service.</p>
  </div>
{:else}
  <div class="compteurs" role="group" aria-label="Filtrer les lits">
    {#each etats as e (e.id)}
      <button type="button" class="compteur lits-{e.id}" aria-pressed={filtre === e.id} onclick={() => (filtre = filtre === e.id ? '' : e.id)}>
        <span class="chiffre">{compteurs[e.id]}</span>
        <span class="titre">{e.titre}</span>
        <span class="petit">{e.aide}</span>
      </button>
    {/each}
  </div>

  {#if aNettoyer.length > 0}
    <div class="bandeau-nettoyage" role="status">
      <span>
        {#if aNettoyer.length === 1}
          <strong>1 lit à nettoyer</strong> après une sortie ou un transfert. Remettez-le « libre » une fois prêt.
        {:else}
          <strong>{aNettoyer.length} lits à nettoyer</strong> après une sortie ou un transfert. Remettez-les « libres » une fois prêts.
        {/if}
      </span>
      <span class="rangee">
        {#each aNettoyer as l (l.id)}
          <button class="secondaire petit-bouton" disabled={envoi} onclick={() => liberer(l)}>{l.nom} prêt</button>
        {/each}
      </span>
    </div>
  {/if}

  {#if message}<p class="succes" role="status">{message}</p>{/if}

  {#if choisi}
    <section class="panneau" aria-label="Lit {choisi.nom}">
      <div class="entete">
        <div class="pile">
          <h2>Lit {choisi.nom} <span class="puce lit-{choisi.statut}">{libelleEtat[choisi.statut]}</span></h2>
          <p class="petit">{choisi.service}{choisi.chambre ? ` · ${choisi.chambre}` : ''} · depuis le {dateHeure(choisi.statutLe)}</p>
        </div>
        <button class="discret petit-bouton" onclick={fermer}>Fermer</button>
      </div>
      {#if erreurAction}<p class="alerte" role="alert">{erreurAction}</p>{/if}

      {#if choisi.sejour}
        {@const s = choisi.sejour}
        <dl class="fiche-sejour">
          <div><dt class="etiquette">Patient</dt><dd><a href="#/module/patients/{s.patient.id}"><strong>{s.patient.nomComplet}</strong></a> <span class="mono petit">{s.patient.numero}</span> · {age(s.patient.age)}</dd></div>
          <div><dt class="etiquette">Séjour</dt><dd class="mono">{s.numero}</dd></div>
          <div><dt class="etiquette">Entré le</dt><dd>{dateHeure(s.admisLe)} · {jours(s.jours)}</dd></div>
          <div><dt class="etiquette">Médecin responsable</dt><dd>{s.medecin}</dd></div>
          <div class="large"><dt class="etiquette">Motif</dt><dd>{s.motif}</dd></div>
        </dl>
        <div><a class="bouton petit-bouton" href="#/module/hospitalisation/{s.id}">Ouvrir le dossier du séjour</a> <span class="petit">plan de prise, soins, compte rendu opératoire</span></div>
        {#if parcours && parcours.length > 1}
          <div class="pile" style="gap:0.3rem">
            <span class="etiquette">Parcours</span>
            <ol class="parcours">
              {#each parcours as m, i (i)}
                <li>
                  {m.lit} <span class="petit">({m.service})</span>
                  {m.fin ? `du ${dateHeure(m.debut)} au ${dateHeure(m.fin)}` : `depuis le ${dateHeure(m.debut)}`}{#if m.motif}{' · '}<em>{m.motif}</em>{/if}
                </li>
              {/each}
            </ol>
          </div>
        {/if}

        {#if action === 'transfert'}
          <form class="pile" onsubmit={transferer}>
            <h3>Transférer vers un autre lit</h3>
            {#if litsLibres.length === 0}
              <p class="info">Aucun lit libre pour l'instant.</p>
            {:else}
              <div class="grille-champs">
                <label class="champ">Nouveau lit
                  <select id="transfert-lit" bind:value={transfert.litId}>
                    {#each litsLibres as l (l.id)}
                      <option value={l.id}>{l.nom} · {l.service}{l.chambre ? ` · ${l.chambre}` : ''}{l.statut === 'reserve' ? ' (réservé)' : ''}</option>
                    {/each}
                  </select>
                </label>
                <label class="champ">Motif du transfert (facultatif) <input id="transfert-motif" bind:value={transfert.motif} maxlength="200" /></label>
              </div>
            {/if}
            <div class="rangee">
              <button type="submit" disabled={envoi || litsLibres.length === 0}>{envoi ? 'Transfert…' : 'Transférer'}</button>
              <button type="button" class="discret" onclick={() => (action = '')}>Annuler</button>
            </div>
          </form>
        {:else if action === 'sortie'}
          <form class="pile" onsubmit={sortir}>
            <h3>Prononcer la sortie</h3>
            <div class="grille-champs">
              <label class="champ">Mode de sortie
                <select id="sortie-mode" bind:value={sortie.mode} required>
                  <option value="" disabled>Choisir…</option>
                  {#each t.modesSortie as m (m.valeur)}<option value={m.valeur}>{m.libelle}</option>{/each}
                </select>
              </label>
              <label class="champ large">Note de sortie (facultatif)
                <textarea id="sortie-note" bind:value={sortie.note} maxlength="500" placeholder="Consignes, rendez-vous de contrôle…"></textarea>
              </label>
            </div>
            <div class="rangee">
              <button type="submit" disabled={envoi || !sortie.mode}>{envoi ? 'Enregistrement…' : 'Confirmer la sortie'}</button>
              <button type="button" class="discret" onclick={() => (action = '')}>Annuler</button>
            </div>
          </form>
        {:else if t.medecin}
          <div class="rangee">
            <button onclick={() => ouvrir('transfert')}>Transférer</button>
            <button class="secondaire" onclick={() => ouvrir('sortie')}>Prononcer la sortie</button>
          </div>
        {:else}
          <p class="petit">Seul un médecin peut transférer ce patient ou prononcer sa sortie.</p>
        {/if}
      {:else if choisi.statut === 'nettoyage'}
        <p>Ce lit attend d'être nettoyé. Remettez-le « libre » quand il est prêt à accueillir un patient.</p>
        <div class="rangee"><button disabled={envoi} onclick={() => liberer(choisi)}>Le lit est prêt : le remettre libre</button></div>
      {:else if action === 'admission'}
        <form class="pile" onsubmit={admettre}>
          <h3>Hospitaliser un patient dans ce lit</h3>
          <div class="grille-champs">
            <div class="champ large">
              <span>Patient</span>
              <ChoixPatient bind:patient={admission.patient} id="admission-patient" onErreur={gerer} />
            </div>
            <label class="champ">Médecin responsable
              <select id="admission-medecin" bind:value={admission.medecinId}>
                {#each t.medecins as m (m.id)}<option value={m.id}>{m.nomComplet}</option>{/each}
              </select>
            </label>
            <label class="champ large">Motif d'hospitalisation
              <textarea id="admission-motif" bind:value={admission.motif} maxlength="300" required placeholder="Paludisme grave, surveillance post-opératoire…"></textarea>
            </label>
          </div>
          <div class="rangee">
            <button type="submit" disabled={envoi}>{envoi ? 'Admission…' : 'Admettre'}</button>
            <button type="button" class="discret" onclick={() => (action = '')}>Annuler</button>
          </div>
        </form>
      {:else if action === 'reservation'}
        <form class="pile" onsubmit={reserver}>
          <h3>Réserver ce lit</h3>
          <label class="champ">Pour qui ?
            <input id="reservation-note" bind:value={reservation} maxlength="120" required placeholder="Mme Kabila, césarienne demain matin" />
          </label>
          <div class="rangee">
            <button type="submit" disabled={envoi}>Réserver</button>
            <button type="button" class="discret" onclick={() => (action = '')}>Annuler</button>
          </div>
        </form>
      {:else}
        {#if choisi.statut === 'reserve'}<p class="info">Réservé pour : <strong>{choisi.note}</strong></p>{/if}
        <div class="rangee">
          {#if t.medecin}<button onclick={() => ouvrir('admission')}>Admettre un patient</button>{/if}
          {#if choisi.statut === 'libre'}
            <button class="secondaire" onclick={() => ouvrir('reservation')}>Réserver</button>
          {:else}
            <button class="secondaire" disabled={envoi} onclick={() => liberer(choisi)}>Annuler la réservation</button>
          {/if}
        </div>
        {#if !t.medecin}<p class="petit">L'admission d'un patient est faite par un médecin.</p>{/if}
      {/if}
    </section>
  {/if}

  {#each services as g (g.id)}
    {@const lits = filtre ? g.lits.filter((l) => l.statut === filtre) : g.lits}
    {#if lits.length > 0}
      <section class="pile">
        <h2>{g.nom} <span class="compte">{g.occupes} / {g.lits.length} occupés</span></h2>
        <div class="carte-lits">
          {#each lits as l (l.id)}
            <button type="button" class="lit lit-{l.statut}" aria-pressed={choisiId === l.id} onclick={() => choisir(l)}>
              <span class="haut">
                <strong class="nom-lit">{l.nom}</strong>
                <span class="puce lit-{l.statut}">{libelleEtat[l.statut]}</span>
              </span>
              {#if l.chambre}<span class="petit">{l.chambre}</span>{/if}
              {#if l.sejour}
                <span class="occupant">{l.sejour.patient.nomComplet}</span>
                <span class="petit">{age(l.sejour.patient.age)} · {jours(l.sejour.jours)} · {l.sejour.medecin}</span>
              {:else if l.statut === 'reserve'}
                <span class="petit">Pour : {l.note}</span>
              {/if}
            </button>
          {/each}
        </div>
      </section>
    {/if}
  {/each}
{/if}
