<script>
  import { montant } from './api.js';

  // Choix du médecin, du service, de la salle et du type de consultation.
  // Le service choisi filtre les salles et les types de consultation.
  let { orientation = $bindable(), refs, prefixe = 'or', avecPrix = true } = $props();

  let salles = $derived(refs.salles.filter((s) => !orientation.serviceId || !s.serviceId || s.serviceId === orientation.serviceId));
  let types = $derived(
    refs.typesConsultation.filter((t) => !orientation.serviceId || !t.serviceId || t.serviceId === orientation.serviceId),
  );
  let prix = $derived(refs.typesConsultation.find((t) => t.id === orientation.typeConsultationId)?.prix);

  // Une salle ou un type qui ne correspond plus au service est retiré.
  $effect(() => {
    if (orientation.salleId && !salles.some((s) => s.id === orientation.salleId)) orientation.salleId = null;
    if (orientation.typeConsultationId && !types.some((t) => t.id === orientation.typeConsultationId))
      orientation.typeConsultationId = null;
  });
</script>

<div class="grille-champs">
  <label class="champ">
    Médecin
    <select id="{prefixe}-medecin" bind:value={orientation.medecinId}>
      <option value={null}>Pas de médecin précis</option>
      {#each refs.medecins as m (m.id)}<option value={m.id}>{m.nomComplet}</option>{/each}
    </select>
  </label>
  <label class="champ">
    Service
    <select id="{prefixe}-service" bind:value={orientation.serviceId}>
      <option value={null}>—</option>
      {#each refs.services as s (s.id)}<option value={s.id}>{s.nom}</option>{/each}
    </select>
  </label>
  <label class="champ">
    Salle
    <select id="{prefixe}-salle" bind:value={orientation.salleId}>
      <option value={null}>—</option>
      {#each salles as s (s.id)}<option value={s.id}>{s.nom}</option>{/each}
    </select>
  </label>
  <label class="champ">
    Type de consultation
    <select id="{prefixe}-type" bind:value={orientation.typeConsultationId}>
      <option value={null}>—</option>
      {#each types as t (t.id)}<option value={t.id}>{t.nom}</option>{/each}
    </select>
    {#if avecPrix && prix !== undefined}<span class="aide">Prix : <strong class="mono">{montant(prix, refs.monnaie)}</strong></span>{/if}
  </label>
</div>
{#if !refs.medecins.length && !refs.services.length}
  <p class="info">Aucun médecin ni service n'est encore enregistré. Le directeur les ajoute dans les paramètres (services) et le personnel (médecins).</p>
{/if}
