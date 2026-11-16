<script>
  import { onMount } from 'svelte';
  import { api, heure, jourLong, majuscule, decalerJour } from '../lib/api.js';
  import ChoixPatient from '../lib/ChoixPatient.svelte';
  import ChoixOrientation from '../lib/ChoixOrientation.svelte';
  import Icone from '../lib/Icone.svelte';

  // Agenda d'un jour, filtré par médecin, service ou salle.
  let { refs, gerer } = $props();

  let jour = $state(refs.aujourdhui);
  let filtre = $state({ medecinId: '', serviceId: '', salleId: '' });
  let rdvs = $state([]);
  let erreur = $state('');
  let message = $state('');
  let montrerAnnules = $state(false);

  let nouveau = $state(null);
  let erreurNouveau = $state('');
  let envoi = $state(false);
  let confirmerAnnulation = $state(null);

  const durees = [10, 15, 20, 30, 45, 60, 90];
  const libelles = { prevu: 'Prévu', arrive: 'Arrivé', absent: 'Absent', annule: 'Annulé' };

  onMount(() => {
    // Un médecin voit d'abord son propre agenda.
    if (refs.medecins.some((m) => m.id === refs.moiId)) filtre.medecinId = String(refs.moiId);
    charger();
  });

  async function charger() {
    try {
      rdvs = (await api.accueil.agenda(jour, filtre)).rendezVous;
      erreur = '';
    } catch (e) {
      if (!gerer(e)) erreur = e.message;
    }
  }

  function changerJour(j) {
    if (!j) return;
    jour = j;
    message = '';
    charger();
  }

  function ouvrirNouveau() {
    erreurNouveau = '';
    // Heure proposée : la prochaine demi-heure (aujourd'hui) ou 8 h.
    let h = '08:00';
    if (jour === refs.aujourdhui) {
      const d = new Date();
      d.setMinutes(d.getMinutes() < 30 ? 30 : 60, 0, 0);
      h = `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
    }
    nouveau = {
      patient: null,
      jour,
      heure: h,
      duree: 20,
      orientation: {
        medecinId: filtre.medecinId ? Number(filtre.medecinId) : null,
        serviceId: filtre.serviceId ? Number(filtre.serviceId) : null,
        salleId: filtre.salleId ? Number(filtre.salleId) : null,
        typeConsultationId: null,
      },
      motif: '',
      teleconsultation: false,
    };
  }

  async function prendre(ev) {
    ev.preventDefault();
    if (!nouveau.patient) {
      erreurNouveau = 'Choisissez le patient.';
      return;
    }
    erreurNouveau = '';
    envoi = true;
    try {
      const r = await api.accueil.prendreRendezVous({
        patientId: nouveau.patient.id,
        debut: `${nouveau.jour}T${nouveau.heure}`,
        duree: Number(nouveau.duree),
        ...nouveau.orientation,
        motif: nouveau.motif,
        teleconsultation: nouveau.teleconsultation,
      });
      message = `Rendez-vous pris pour ${r.patient.nomComplet}, ${jourLong(nouveau.jour)} à ${nouveau.heure}${r.teleconsultation ? ', en téléconsultation' : ''}.`;
      if (r.facture)
        message += ` Facture ${r.facture} faite : le patient la paie depuis son espace patient (Mobile Money) ou à la caisse, avant l'appel.`;
      if (r.sansAccesPatient)
        message += ` Attention : ${r.patient.nomComplet} n'a pas encore de code d'accès à son espace patient. Donnez-le-lui depuis son dossier (onglet « Espace patient ») : c'est là qu'il rejoindra l'appel.`;
      jour = nouveau.jour;
      nouveau = null;
      await charger();
    } catch (e) {
      if (!gerer(e)) erreurNouveau = e.message;
    } finally {
      envoi = false;
    }
  }

  async function statut(r, s, texte) {
    message = erreur = '';
    confirmerAnnulation = null;
    try {
      const rep = await api.accueil.statutRendezVous(r.id, s);
      message = rep?.avis ? `${texte} ${rep.avis}` : texte;
      await charger();
    } catch (e) {
      if (!gerer(e)) erreur = e.message;
    }
  }

  let visibles = $derived(rdvs.filter((r) => montrerAnnules || r.statut !== 'annule'));
  let annules = $derived(rdvs.filter((r) => r.statut === 'annule').length);
  const fin = (r) => {
    const [h, m] = heure(r.debut).split(':').map(Number);
    const t = h * 60 + m + r.duree;
    return `${String(Math.floor(t / 60) % 24).padStart(2, '0')}:${String(t % 60).padStart(2, '0')}`;
  };
  const destination = (r) => [r.medecin, r.service, r.salle].filter(Boolean).join(' · ');
</script>

<div class="barre-agenda">
  <div class="rangee">
    <button class="secondaire petit-bouton" onclick={() => changerJour(decalerJour(jour, -1))} aria-label="Jour précédent">←</button>
    <input id="agenda-jour" type="date" value={jour} onchange={(e) => changerJour(e.currentTarget.value)} style="width:auto" />
    <button class="secondaire petit-bouton" onclick={() => changerJour(decalerJour(jour, 1))} aria-label="Jour suivant">→</button>
    {#if jour !== refs.aujourdhui}<button class="discret petit-bouton" onclick={() => changerJour(refs.aujourdhui)}>Aujourd'hui</button>{/if}
    <strong>{majuscule(jourLong(jour))}</strong>
  </div>
  {#if !nouveau}<button onclick={ouvrirNouveau}>Nouveau rendez-vous</button>{/if}
</div>

<div class="filtres">
  <label class="champ">
    Médecin
    <select id="filtre-medecin" bind:value={filtre.medecinId} onchange={charger}>
      <option value="">Tous</option>
      {#each refs.medecins as m (m.id)}<option value={String(m.id)}>{m.nomComplet}</option>{/each}
    </select>
  </label>
  <label class="champ">
    Service
    <select id="filtre-service" bind:value={filtre.serviceId} onchange={charger}>
      <option value="">Tous</option>
      {#each refs.services as s (s.id)}<option value={String(s.id)}>{s.nom}</option>{/each}
    </select>
  </label>
  <label class="champ">
    Salle
    <select id="filtre-salle" bind:value={filtre.salleId} onchange={charger}>
      <option value="">Toutes</option>
      {#each refs.salles as s (s.id)}<option value={String(s.id)}>{s.nom}</option>{/each}
    </select>
  </label>
</div>

{#if message}<p class="succes" role="status">{message}</p>{/if}
{#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}

{#if nouveau}
  <form class="panneau" onsubmit={prendre}>
    <h2>Nouveau rendez-vous</h2>
    {#if erreurNouveau}<p class="alerte" role="alert">{erreurNouveau}</p>{/if}
    <div class="champ">
      Patient
      <ChoixPatient bind:patient={nouveau.patient} id="rdv-patient" onErreur={gerer} />
    </div>
    <div class="grille-champs">
      <label class="champ">Date <input id="rdv-jour" type="date" min={refs.aujourdhui} bind:value={nouveau.jour} required /></label>
      <label class="champ">Heure <input id="rdv-heure" type="time" step="300" bind:value={nouveau.heure} required /></label>
      <label class="champ">
        Durée
        <select id="rdv-duree" bind:value={nouveau.duree}>
          {#each durees as d (d)}<option value={d}>{d} minutes</option>{/each}
        </select>
      </label>
    </div>
    <label class="case">
      <input id="rdv-teleconsultation" type="checkbox" bind:checked={nouveau.teleconsultation} />
      Téléconsultation : le patient reste chez lui, le médecin l'appelle en vidéo
    </label>
    {#if nouveau.teleconsultation}
      <p class="petit" style="margin:0">
        Choisissez le médecin. Le patient rejoindra l'appel depuis son espace patient, à l'heure du rendez-vous.
        Le prix du type de consultation est facturé dès maintenant : il se paie avant l'appel.
      </p>
    {/if}
    <ChoixOrientation bind:orientation={nouveau.orientation} {refs} prefixe="rdv" />
    <label class="champ">Motif <input id="rdv-motif" bind:value={nouveau.motif} placeholder="Contrôle, suivi de grossesse, résultat…" /></label>
    <div class="rangee">
      <button type="submit" disabled={envoi}>{envoi ? 'Enregistrement…' : 'Prendre le rendez-vous'}</button>
      <button type="button" class="discret" onclick={() => (nouveau = null)}>Annuler</button>
    </div>
  </form>
{/if}

<ol class="agenda">
  {#each visibles as r (r.id)}
    <li class="creneau statut-{r.statut}">
      <div class="horaire mono">
        <strong>{heure(r.debut)}</strong>
        <span class="petit">{fin(r)}</span>
      </div>
      <div class="pile" style="gap:0.15rem;min-width:0">
        <div class="rangee" style="gap:0.5rem">
          <a href="#/module/patients/{r.patient.id}" class="nom-patient">{r.patient.nomComplet}</a>
          <span class="puce rdv-{r.statut}">{libelles[r.statut]}</span>
          {#if r.teleconsultation}<span class="puce info"><Icone nom="video" taille={14} />Téléconsultation</span>{/if}
        </div>
        <span class="petit">{(r.teleconsultation ? [r.medecin, r.service].filter(Boolean).join(' · ') : destination(r)) || '—'}{r.typeConsultation ? ` · ${r.typeConsultation}` : ''}</span>
        {#if r.motif}<span class="petit">Motif : {r.motif}</span>{/if}
        {#if r.patient.telephone}<span class="petit mono">{r.patient.telephone}</span>{/if}
      </div>
      <div class="actions-creneau">
        {#if r.statut === 'prevu'}
          {#if confirmerAnnulation === r.id}
            <span class="petit">Annuler ce rendez-vous ?</span>
            <button class="danger petit-bouton" onclick={() => statut(r, 'annule', 'Rendez-vous annulé.')}>Oui, annuler</button>
            <button class="discret petit-bouton" onclick={() => (confirmerAnnulation = null)}>Non</button>
          {:else}
            <button class="discret petit-bouton" onclick={() => (confirmerAnnulation = r.id)}>Annuler</button>
            {#if jour <= refs.aujourdhui}
              <button class="discret petit-bouton" onclick={() => statut(r, 'absent', `${r.patient.nomComplet} est noté absent.`)}>Absent</button>
            {/if}
          {/if}
        {:else if r.statut === 'annule' || r.statut === 'absent'}
          <button class="discret petit-bouton" onclick={() => statut(r, 'prevu', 'Rendez-vous rétabli.')}>Rétablir</button>
        {/if}
      </div>
    </li>
  {:else}
    <li class="vide carte">Aucun rendez-vous ce jour-là.</li>
  {/each}
</ol>
{#if annules}
  <label class="case petit"><input type="checkbox" bind:checked={montrerAnnules} /> Montrer les {annules} rendez-vous annulés</label>
{/if}
{#if jour === refs.aujourdhui}
  <p class="petit">Quand le patient arrive, enregistrez son arrivée dans la <a href="#/module/rendez-vous">file du jour</a>.</p>
{/if}
