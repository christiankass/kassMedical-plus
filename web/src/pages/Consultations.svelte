<script>
  import { onMount } from 'svelte';
  import { api, age, heure, depuis, dateHeure } from '../lib/api.js';
  import ChoixPatient from '../lib/ChoixPatient.svelte';
  import Icone from '../lib/Icone.svelte';

  // Accueil du module « Consultations » : les patients qui attendent ce
  // médecin, ses consultations du jour et les avis que ses confrères lui
  // demandent.
  // distance : médecin connecté depuis chez lui, qui ne voit que ses
  // téléconsultations.
  let { onSessionPerdue, distance = false } = $props();

  let t = $state(null);
  let erreur = $state('');
  let patient = $state(null);
  let envoi = $state(false);
  let maintenant = $state(Date.now());
  let reponses = $state({}); // avis id -> texte
  let message = $state('');

  onMount(() => {
    charger();
    const i = setInterval(() => {
      maintenant = Date.now();
      charger();
    }, 15000);
    return () => clearInterval(i);
  });

  async function charger() {
    try {
      t = await api.consultations.tableau();
    } catch (e) {
      if (!gerer(e)) erreur = e.message;
    }
  }

  function gerer(e) {
    if (e.statut === 401) {
      onSessionPerdue(e.message);
      return true;
    }
    return false;
  }

  async function commencer(patientId, passageId = null) {
    erreur = '';
    envoi = true;
    try {
      const c = await api.consultations.commencer(patientId, passageId);
      location.hash = `#/module/consultations/${c.id}`;
    } catch (e) {
      if (!gerer(e)) erreur = e.message;
    } finally {
      envoi = false;
    }
  }

  // Téléconsultation : le patient entre dans la file sans venir, puis la
  // consultation s'ouvre ; l'appel se lance depuis la consultation.
  async function commencerTele(r) {
    erreur = '';
    envoi = true;
    try {
      const c = await api.consultations.commencerTeleconsultation(r.id);
      location.hash = `#/module/consultations/${c.id}`;
    } catch (e) {
      if (!gerer(e)) erreur = e.message;
    } finally {
      envoi = false;
    }
  }

  async function repondre(ev, a) {
    ev.preventDefault();
    erreur = message = '';
    try {
      await api.consultations.repondreAvis(a.id, reponses[a.id] ?? '');
      message = `Votre avis a été transmis à ${a.demandeur}.`;
      delete reponses[a.id];
      await charger();
    } catch (e) {
      if (!gerer(e)) erreur = e.message;
    }
  }

  let ouvertes = $derived(t?.consultations.filter((c) => c.statut === 'ouverte') ?? []);
  let cloturees = $derived(t?.consultations.filter((c) => c.statut === 'cloturee') ?? []);
  let avisEnAttente = $derived(t?.avis.filter((a) => !a.reponduLe) ?? []);
  let avisRepondus = $derived(t?.avis.filter((a) => a.reponduLe) ?? []);
  // Un patient dont la consultation est déjà ouverte n'est pas proposé deux fois.
  let teleconsultations = $derived(t?.teleconsultations ?? []);
  // Les téléconsultations ont leur propre liste, au-dessus.
  let aVoir = $derived(
    t?.aVoir.filter(
      (p) => !ouvertes.some((c) => c.patient.id === p.patient.id) && !teleconsultations.some((r) => r.id === p.rendezVousId),
    ) ?? [],
  );
</script>

<div class="entete">
  <div class="pile">
    {#if distance}
      <h1>Mes téléconsultations</h1>
      <p class="sous-titre">Depuis chez vous. Tout ce que vous écrivez est enregistré directement sur le serveur de la clinique.</p>
    {:else}
      <h1>Consultations</h1>
      <p class="sous-titre">Vos patients du jour, vos consultations et les avis que vos confrères vous demandent.</p>
    {/if}
  </div>
</div>

{#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}
{#if message}<p class="succes" role="status">{message}</p>{/if}

{#if t}
  {#if avisEnAttente.length}
    <section class="pile" style="gap:0.6rem">
      <h2>Avis demandés par vos confrères <span class="compte">{avisEnAttente.length}</span></h2>
      {#each avisEnAttente as a (a.id)}
        <form class="carte avis-recu" onsubmit={(ev) => repondre(ev, a)}>
          <div class="rangee" style="justify-content:space-between">
            <div>
              <strong>{a.demandeur}</strong> vous demande votre avis sur
              <strong>{a.patient.nomComplet}</strong> <span class="petit">({a.patient.sexe}, {age(a.patient.age)})</span>
            </div>
            <a class="petit" href="#/module/consultations/{a.consultationId}">Lire la consultation</a>
          </div>
          <blockquote class="question">{a.question}</blockquote>
          <label class="champ">
            Votre réponse
            <textarea id="reponse-{a.id}" rows="3" bind:value={reponses[a.id]}></textarea>
          </label>
          <div><button type="submit" class="petit-bouton">Envoyer mon avis</button></div>
        </form>
      {/each}
    </section>
  {/if}

  {#if distance && !teleconsultations.length}
    <p class="vide carte">Aucune téléconsultation à faire aujourd'hui. Les rendez-vous en téléconsultation que l'accueil
      prend pour vous apparaîtront ici le jour venu.</p>
  {/if}
  {#if teleconsultations.length}
    <section class="pile" style="gap:0.6rem">
      <h2>Téléconsultations du jour <span class="compte">{teleconsultations.length}</span></h2>
      <div class="grille-tele">
        {#each teleconsultations as r (r.id)}
          <article class="carte ticket tele" class:en-cours={r.statut === 'arrive'}>
            <div class="ticket-tete">
              <span class="pastille-tele"><Icone nom="video" taille={20} /></span>
              <div class="pile" style="gap:0">
                <strong>{r.patient.nomComplet}</strong>
                <span class="petit">{r.patient.sexe}, {age(r.patient.age)}{r.motif ? ` · ${r.motif}` : ''}</span>
              </div>
              <span class="mono">{heure(r.debut)}</span>
            </div>
            <div class="rangee">
              <button class="petit-bouton" disabled={envoi} onclick={() => commencerTele(r)}>
                {r.statut === 'arrive' ? 'Ouvrir la consultation' : 'Commencer la téléconsultation'}
              </button>
              {#if r.patient.telephone}<span class="petit mono">{r.patient.telephone}</span>{/if}
            </div>
          </article>
        {/each}
      </div>
    </section>
  {/if}

  {#if distance}
    {#if cloturees.length}
      <section class="pile" style="gap:0.6rem">
        <h2>Terminées aujourd'hui</h2>
        <ul class="liste-simple carte">
          {#each cloturees as c (c.id)}
            <li>
              <div class="rangee" style="justify-content:space-between">
                <a class="nom-patient" href="#/module/consultations/{c.id}">{c.patient.nomComplet}</a>
                <span class="puce actif">Clôturée à {heure(c.clotureLe)}</span>
              </div>
              <span class="petit">{#if c.code}<span class="mono code-cim">{c.code}</span>&nbsp;{/if}{c.diagnostic || '—'}</span>
            </li>
          {/each}
        </ul>
      </section>
    {/if}
  {:else}
  <div class="deux-colonnes">
    <section class="pile" style="gap:0.6rem">
      <h2>Patients qui vous attendent <span class="compte">{aVoir.length}</span></h2>
      {#each aVoir as p (p.id)}
        <article class="ticket carte" class:en-cours={p.statut === 'consultation'}>
          <div class="ticket-tete">
            <span class="numero">{p.numero}</span>
            <div class="pile" style="gap:0">
              <strong>{p.patient.nomComplet}</strong>
              <span class="petit">{p.patient.sexe}, {age(p.patient.age)}{p.motif ? ` · ${p.motif}` : ''}</span>
            </div>
            <span class="attente" title="Arrivé à {heure(p.arriveLe)}">{depuis(p.arriveLe, maintenant)}</span>
          </div>
          <div class="rangee">
            <button class="petit-bouton" disabled={envoi} onclick={() => commencer(p.patient.id, p.id)}>
              {p.statut === 'consultation' ? 'Ouvrir la consultation' : 'Appeler et consulter'}
            </button>
            {#if !p.medecinId}<span class="petit">Adressé au service, sans médecin précis</span>{/if}
          </div>
        </article>
      {:else}
        <p class="vide carte">Personne ne vous attend dans la file pour l'instant.</p>
      {/each}

      <div class="carte pile" style="gap:0.6rem">
        <h3>Consulter un autre patient</h3>
        <p class="petit">Pour un patient qui n'est pas passé par l'accueil (urgence, visite en salle…).</p>
        <ChoixPatient bind:patient id="consulter-patient" onErreur={gerer} />
        {#if patient}
          <div><button disabled={envoi} onclick={() => commencer(patient.id)}>Commencer la consultation</button></div>
        {/if}
      </div>
    </section>

    <section class="pile" style="gap:0.6rem">
      <h2>Mes consultations du jour</h2>
      {#if ouvertes.length}
        <ul class="liste-simple carte">
          {#each ouvertes as c (c.id)}
            <li>
              <div class="rangee" style="justify-content:space-between">
                <a class="nom-patient" href="#/module/consultations/{c.id}">{c.patient.nomComplet}</a>
                <span class="puce info">En cours depuis {depuis(c.commenceLe, maintenant)}</span>
              </div>
              <span class="petit">{c.plainte || 'Plainte non encore notée'}</span>
            </li>
          {/each}
        </ul>
      {/if}
      {#if cloturees.length}
        <ul class="liste-simple carte">
          {#each cloturees as c (c.id)}
            <li>
              <div class="rangee" style="justify-content:space-between">
                <a class="nom-patient" href="#/module/consultations/{c.id}">{c.patient.nomComplet}</a>
                <span class="puce actif">Clôturée à {heure(c.clotureLe)}</span>
              </div>
              <span class="petit">{#if c.code}<span class="mono code-cim">{c.code}</span>&nbsp;{/if}{c.diagnostic || '—'}</span>
            </li>
          {/each}
        </ul>
      {/if}
      {#if !ouvertes.length && !cloturees.length}
        <p class="vide carte">Aucune consultation aujourd'hui.</p>
      {/if}

      {#if avisRepondus.length}
        <details class="carte">
          <summary class="petit">Avis que vous avez donnés ({avisRepondus.length})</summary>
          <ul class="liste-simple" style="margin-top:0.75rem">
            {#each avisRepondus as a (a.id)}
              <li>
                <span><strong>{a.patient.nomComplet}</strong>, pour {a.demandeur}</span>
                <span class="petit">Répondu le {dateHeure(a.reponduLe)}</span>
              </li>
            {/each}
          </ul>
        </details>
      {/if}
    </section>
  </div>
  {/if}
{/if}

<style>
  .grille-tele { display: grid; grid-template-columns: repeat(auto-fill, minmax(320px, 1fr)); gap: 0.75rem; }
  .pastille-tele {
    display: inline-flex; align-items: center; justify-content: center; width: 40px; height: 40px;
    border-radius: 999px; background: color-mix(in srgb, var(--accent, #1f6fd6) 12%, transparent); color: var(--accent, #1f6fd6);
  }
</style>
