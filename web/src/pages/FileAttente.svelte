<script>
  import { onMount } from 'svelte';
  import { api, age, depuis, heure, montant, jourLong, majuscule } from '../lib/api.js';
  import ChoixPatient from '../lib/ChoixPatient.svelte';
  import ChoixOrientation from '../lib/ChoixOrientation.svelte';

  // La file du jour, rafraîchie toute seule : en attente, en consultation,
  // terminés. Chaque poste voit la même file en temps réel.
  let { refs, gerer } = $props();

  let passages = $state([]);
  let rdvDuJour = $state([]);
  let erreur = $state('');
  let message = $state('');
  let maintenant = $state(Date.now());
  let filtreMedecin = $state(''); // '' = tous, 'moi' = mes patients
  let estMedecin = $derived(refs.medecins.some((m) => m.id === refs.moiId));

  // Nouvelle arrivée
  let arrivee = $state(null);
  let envoi = $state(false);
  let erreurArrivee = $state('');

  // Réorientation
  let reorientation = $state(null); // { id, orientation }

  const RAFRAICHIR = 15000;

  onMount(() => {
    if (estMedecin) filtreMedecin = 'moi';
    charger();
    const t = setInterval(() => {
      maintenant = Date.now();
      charger();
    }, RAFRAICHIR);
    return () => clearInterval(t);
  });

  async function charger() {
    try {
      const [f, a] = await Promise.all([api.accueil.file(), api.accueil.agenda(refs.aujourdhui)]);
      passages = f.passages;
      // Une téléconsultation ne passe pas par l'accueil : le médecin la commence.
      rdvDuJour = a.rendezVous.filter((r) => r.statut === 'prevu' && !r.teleconsultation);
      erreur = '';
    } catch (e) {
      if (!gerer(e)) erreur = e.message;
    }
  }

  async function agir(action, texte) {
    message = erreur = '';
    try {
      await action();
      message = texte;
      await charger();
      return true;
    } catch (e) {
      if (!gerer(e)) erreur = e.message;
      return false;
    }
  }

  const vide = () => ({ medecinId: null, serviceId: null, salleId: null, typeConsultationId: null });

  function ouvrirArrivee(rdv = null) {
    erreurArrivee = '';
    arrivee = rdv
      ? {
          patient: { ...rdv.patient },
          rendezVousId: rdv.id,
          orientation: {
            medecinId: rdv.medecinId,
            serviceId: rdv.serviceId,
            salleId: rdv.salleId,
            typeConsultationId: rdv.typeConsultationId,
          },
          motif: rdv.motif,
        }
      : { patient: null, rendezVousId: null, orientation: vide(), motif: '' };
  }

  async function enregistrerArrivee(ev) {
    ev.preventDefault();
    if (!arrivee.patient) {
      erreurArrivee = 'Choisissez le patient.';
      return;
    }
    erreurArrivee = '';
    envoi = true;
    try {
      const p = await api.accueil.arrivee({
        patientId: arrivee.patient.id,
        rendezVousId: arrivee.rendezVousId,
        ...arrivee.orientation,
        motif: arrivee.motif,
      });
      message = `${p.patient.nomComplet} est dans la file avec le numéro ${p.numero}.`;
      arrivee = null;
      await charger();
    } catch (e) {
      if (!gerer(e)) erreurArrivee = e.message;
    } finally {
      envoi = false;
    }
  }

  async function reorienter(ev) {
    ev.preventDefault();
    if (await agir(() => api.accueil.reorienter(reorientation.id, reorientation.orientation), 'Patient réorienté.'))
      reorientation = null;
  }

  let visibles = $derived(passages.filter((p) => filtreMedecin !== 'moi' || p.medecinId === refs.moiId || !p.medecinId));
  let enAttente = $derived(visibles.filter((p) => p.statut === 'attente'));
  let enConsultation = $derived(visibles.filter((p) => p.statut === 'consultation'));
  let termines = $derived(visibles.filter((p) => p.statut === 'sorti' || p.statut === 'parti').reverse());
  let rdvAttendus = $derived(rdvDuJour.filter((r) => filtreMedecin !== 'moi' || r.medecinId === refs.moiId));

  // Le médecin passe directement à la consultation : elle met le patient
  // « en consultation » dans la file.
  async function consulter(p) {
    message = erreur = '';
    try {
      const c = await api.consultations.commencer(p.patient.id, p.id);
      location.hash = `#/module/consultations/${c.id}`;
    } catch (e) {
      if (!gerer(e)) erreur = e.message;
    }
  }

  const destination = (p) => [p.medecin, p.service, p.salle].filter(Boolean).join(' · ');
</script>

<div class="entete">
  <p class="sous-titre">{majuscule(jourLong(refs.aujourdhui))}</p>
  <div class="rangee">
    {#if estMedecin}
      <label class="case"><input type="checkbox" checked={filtreMedecin === 'moi'} onchange={(e) => (filtreMedecin = e.currentTarget.checked ? 'moi' : '')} /> Seulement mes patients</label>
    {/if}
    {#if !arrivee}<button onclick={() => ouvrirArrivee()}>Enregistrer une arrivée</button>{/if}
  </div>
</div>

{#if message}<p class="succes" role="status">{message}</p>{/if}
{#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}

{#if arrivee}
  <form class="panneau" onsubmit={enregistrerArrivee}>
    <h2>{arrivee.rendezVousId ? 'Arrivée sur rendez-vous' : 'Nouvelle arrivée'}</h2>
    {#if erreurArrivee}<p class="alerte" role="alert">{erreurArrivee}</p>{/if}
    <div class="champ">
      Patient
      <ChoixPatient bind:patient={arrivee.patient} id="arrivee-patient" onErreur={gerer} />
    </div>
    <ChoixOrientation bind:orientation={arrivee.orientation} {refs} prefixe="arrivee" />
    <label class="champ">Motif de la venue <input id="arrivee-motif" bind:value={arrivee.motif} placeholder="Fièvre, contrôle, résultat d'examen…" /></label>
    <div class="rangee">
      <button type="submit" disabled={envoi}>{envoi ? 'Enregistrement…' : 'Mettre dans la file'}</button>
      <button type="button" class="discret" onclick={() => (arrivee = null)}>Annuler</button>
    </div>
  </form>
{/if}

{#if rdvAttendus.length}
  <section class="pile" style="gap:0.5rem">
    <h3>Rendez-vous attendus aujourd'hui</h3>
    <div class="attendus">
      {#each rdvAttendus as r (r.id)}
        <div class="attendu carte">
          <span class="mono heure">{heure(r.debut)}</span>
          <div class="pile" style="gap:0">
            <strong>{r.patient.nomComplet}</strong>
            <span class="petit">{destination(r) || '—'}</span>
          </div>
          <button class="secondaire petit-bouton" onclick={() => ouvrirArrivee(r)}>Arrivé</button>
        </div>
      {/each}
    </div>
  </section>
{/if}

<div class="colonnes-file">
  <section class="colonne">
    <h2>En attente <span class="compte">{enAttente.length}</span></h2>
    {#each enAttente as p (p.id)}
      <article class="ticket carte">
        <div class="ticket-tete">
          <span class="numero">{p.numero}</span>
          <div class="pile" style="gap:0">
            <a href="#/module/patients/{p.patient.id}" class="nom-patient">{p.patient.nomComplet}</a>
            <span class="petit">{p.patient.sexe === 'F' ? 'F' : 'M'}, {age(p.patient.age)}{p.rendezVousId ? ' · sur rendez-vous' : ''}</span>
          </div>
          <span class="attente" class:longue={maintenant - new Date(p.arriveLe) > 3600000} title="Arrivé à {heure(p.arriveLe)}">{depuis(p.arriveLe, maintenant)}</span>
        </div>
        <p class="petit">{destination(p) || '—'}{p.typeConsultation ? ` · ${p.typeConsultation} (${montant(p.prix, refs.monnaie)})` : ''}</p>
        {#if p.motif}<p class="petit">Motif : {p.motif}</p>{/if}
        {#if reorientation?.id === p.id}
          <form class="pile" onsubmit={reorienter}>
            <ChoixOrientation bind:orientation={reorientation.orientation} {refs} prefixe="reor-{p.id}" />
            <div class="rangee">
              <button type="submit" class="petit-bouton">Enregistrer</button>
              <button type="button" class="discret petit-bouton" onclick={() => (reorientation = null)}>Annuler</button>
            </div>
          </form>
        {:else}
          <div class="rangee">
            {#if estMedecin}
              <button class="petit-bouton" onclick={() => consulter(p)}>Appeler et consulter</button>
            {:else}
              <button class="petit-bouton" onclick={() => agir(() => api.accueil.statutPassage(p.id, 'consultation'), `${p.patient.nomComplet} est appelé en consultation.`)}>Appeler</button>
            {/if}
            <button class="discret petit-bouton" onclick={() => (reorientation = { id: p.id, orientation: { medecinId: p.medecinId, serviceId: p.serviceId, salleId: p.salleId, typeConsultationId: p.typeConsultationId } })}>Réorienter</button>
            <button class="discret petit-bouton" onclick={() => agir(() => api.accueil.statutPassage(p.id, 'parti'), `${p.patient.nomComplet} est noté reparti sans être vu.`)}>Reparti</button>
          </div>
        {/if}
      </article>
    {:else}
      <p class="vide carte">Personne n'attend.</p>
    {/each}
  </section>

  <section class="colonne">
    <h2>En consultation <span class="compte">{enConsultation.length}</span></h2>
    {#each enConsultation as p (p.id)}
      <article class="ticket carte en-cours">
        <div class="ticket-tete">
          <span class="numero">{p.numero}</span>
          <div class="pile" style="gap:0">
            <a href="#/module/patients/{p.patient.id}" class="nom-patient">{p.patient.nomComplet}</a>
            <span class="petit">{destination(p) || '—'}</span>
          </div>
          <span class="attente" title="Appelé à {heure(p.appeleLe)}">{depuis(p.appeleLe, maintenant)}</span>
        </div>
        <div class="rangee">
          {#if estMedecin && (!p.medecinId || p.medecinId === refs.moiId)}
            <button class="petit-bouton" onclick={() => consulter(p)}>Ouvrir la consultation</button>
          {/if}
          <button class="petit-bouton" class:secondaire={estMedecin} onclick={() => agir(() => api.accueil.statutPassage(p.id, 'sorti'), `${p.patient.nomComplet} est sorti.`)}>Sortie</button>
          <button class="discret petit-bouton" onclick={() => agir(() => api.accueil.statutPassage(p.id, 'attente'), `${p.patient.nomComplet} est remis en attente.`)}>Remettre en attente</button>
        </div>
      </article>
    {:else}
      <p class="vide carte">Aucune consultation en cours.</p>
    {/each}
  </section>

  <section class="colonne">
    <h2>Terminés <span class="compte">{termines.length}</span></h2>
    {#if termines.length}
      <ul class="liste-simple carte">
        {#each termines as p (p.id)}
          <li>
            <div class="rangee" style="gap:0.5rem">
              <span class="mono petit">{p.numero}</span>
              <a href="#/module/patients/{p.patient.id}" class="nom-patient">{p.patient.nomComplet}</a>
              <span class="puce {p.statut === 'sorti' ? 'actif' : 'inactif'}">{p.statut === 'sorti' ? `Sorti à ${heure(p.sortiLe)}` : 'Reparti sans être vu'}</span>
            </div>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="vide carte">Personne pour l'instant.</p>
    {/if}
  </section>
</div>
<p class="petit">La file se met à jour toute seule toutes les 15 secondes, sur tous les postes.</p>
