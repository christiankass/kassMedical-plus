<script>
  import { onMount } from 'svelte';
  import { api, age, date, montant } from '../lib/api.js';
  import ChoixPatient from '../lib/ChoixPatient.svelte';

  // Préparation d'une facture : ce que le patient doit (coché par
  // défaut), les actes ajoutés à la main, la remise et la part de
  // l'organisme. Le serveur recalcule tout à l'enregistrement.
  let { patientId, venteId, proForma = false, monnaie, remiseMax, directeur, onFacture, onRetour, onErreur } = $props();

  let patient = $state(null);
  let client = $state('');
  let elements = $state([]);
  let dues = $state([]);
  let choisis = $state({});
  let ajouts = $state([]);
  let charge = $state(false);
  let erreur = $state('');
  let envoi = $state(false);

  let remiseEn = $state('pourcent'); // pourcent ou montant
  let remiseSaisie = $state('');
  let motifRemise = $state('');
  let sansOrganisme = $state(false);

  // Pro forma : le patient est facultatif.
  let patientChoisi = $state(null);

  onMount(async () => {
    try {
      if (patientId) {
        const d = await api.caisse.patient(patientId);
        patient = d.patient;
        elements = d.elements;
        dues = d.factures.filter((f) => f.reste > 0);
      } else if (venteId) {
        const d = await api.caisse.vente(venteId);
        client = d.client;
        elements = d.elements;
      }
      choisis = Object.fromEntries(elements.map((e) => [cle(e), true]));
      charge = true;
    } catch (e) {
      onErreur(e);
    }
  });

  // Pro forma pour un patient : on reprend sa prise en charge.
  $effect(() => {
    if (proForma && patientChoisi) {
      api.caisse
        .patient(patientChoisi.id)
        .then((d) => (patient = d.patient))
        .catch(onErreur);
    } else if (proForma) {
      patient = null;
    }
  });

  const cle = (e) => `${e.source}:${e.sourceId}`;

  // Recherche dans les tarifs (actes, examens, consultations).
  let q = $state('');
  let tarifs = $state([]);
  let minuterie;
  function frappe() {
    clearTimeout(minuterie);
    if (q.trim().length < 2) {
      tarifs = [];
      return;
    }
    minuterie = setTimeout(async () => {
      try {
        tarifs = await api.caisse.tarifs(q.trim());
      } catch (e) {
        onErreur(e);
      }
    }, 200);
  }
  function ajouter(t) {
    const deja = ajouts.find((a) => a.type === t.type && a.id === t.id);
    if (deja) deja.quantite = Number(deja.quantite) + 1;
    else ajouts.push({ ...t, quantite: 1 });
    q = '';
    tarifs = [];
  }

  let lignes = $derived([
    ...elements.filter((e) => choisis[cle(e)]).flatMap((e) => e.lignes),
    ...ajouts.map((a) => ({ libelle: a.libelle, montant: a.prix * (Number(a.quantite) || 0) })),
  ]);
  let total = $derived(lignes.reduce((s, l) => s + l.montant, 0));
  let remise = $derived.by(() => {
    const v = Number(String(remiseSaisie).replace(',', '.')) || 0;
    return Math.max(0, Math.round(remiseEn === 'pourcent' ? (total * v) / 100 : v));
  });
  let net = $derived(Math.max(0, total - remise));
  let taux = $derived(patient?.organismeId && !sansOrganisme ? patient.taux : 0);
  let partOrganisme = $derived(Math.floor((net * taux + 50) / 100));
  let partPatient = $derived(net - partOrganisme);
  let tropDeRemise = $derived(!directeur && remise * 100 > total * remiseMax);

  async function creer() {
    erreur = '';
    envoi = true;
    try {
      const f = await api.caisse.facturer({
        patientId: patient?.id ?? null,
        client: patient ? '' : client,
        elements: elements.filter((e) => choisis[cle(e)]).map((e) => ({ source: e.source, sourceId: e.sourceId })),
        ajouts: ajouts.map((a) => ({ type: a.type, id: a.id, quantite: Number(a.quantite) || 0 })),
        remise,
        motifRemise,
        sansOrganisme,
        proForma,
      });
      onFacture(f);
    } catch (e) {
      if (e.statut === 401) onErreur(e);
      else erreur = e.message;
    } finally {
      envoi = false;
    }
  }
</script>

<div class="pile">
  <button class="discret retour" onclick={onRetour}>← Retour à la caisse</button>

  <div class="bandeau-patient carte">
    <div class="pile" style="gap:0.3rem">
      <h2>{proForma ? 'Nouvelle pro forma' : 'Nouvelle facture'}</h2>
      {#if patient}
        <div><strong>{patient.nomComplet}</strong> <span class="mono petit">{patient.numero}</span></div>
        <div class="infos-patient petit">
          <span>{patient.sexe === 'F' ? 'Femme' : 'Homme'}, {age(patient.age)}</span>
          {#if patient.telephone}<span>{patient.telephone}</span>{/if}
          <span>{patient.organisme ? `${patient.organisme} (${patient.taux} %)${patient.matricule ? ', matricule ' + patient.matricule : ''}` : 'Patient privé'}</span>
        </div>
      {:else if venteId}
        <div><strong>{client || 'Client de passage'}</strong> <span class="petit">· vente au comptoir</span></div>
      {/if}
    </div>
    {#if proForma}
      <p class="petit" style="max-width:22rem">Un devis à remettre au patient ou à son entreprise. Il n'est pas encaissé.</p>
    {/if}
  </div>

  {#if proForma}
    <div class="carte grille-champs">
      <div class="champ">
        Patient (facultatif)
        <ChoixPatient id="pf-patient" bind:patient={patientChoisi} chercher={api.caisse.patients} {onErreur} />
      </div>
      {#if !patientChoisi}
        <label class="champ">Ou nom du client <input id="pf-client" bind:value={client} placeholder="Personne ou entreprise" /></label>
      {/if}
    </div>
  {/if}

  {#if dues.length}
    <div class="info rangee" style="justify-content:space-between">
      <span>Ce patient a déjà {dues.length === 1 ? 'une facture' : `${dues.length} factures`} avec un reste à payer :
        <strong>{montant(dues.reduce((s, f) => s + f.reste, 0), monnaie)}</strong>.</span>
      <span class="rangee">
        {#each dues as f (f.id)}
          <button class="secondaire petit-bouton" onclick={() => onFacture(f)}>{f.numero}</button>
        {/each}
      </span>
    </div>
  {/if}

  {#if !proForma && charge}
    <section class="pile">
      <h3>Ce que {patient ? 'le patient' : 'le client'} doit</h3>
      {#if elements.length}
        <div class="tableau">
          <table>
            <thead><tr><th style="width:2.5rem"></th><th>Quoi</th><th>Date</th><th class="nombre">Montant</th></tr></thead>
            <tbody>
              {#each elements as e (cle(e))}
                <tr class:barre-ligne={!choisis[cle(e)]}>
                  <td><input type="checkbox" aria-label="Facturer {e.titre}" bind:checked={choisis[cle(e)]} /></td>
                  <td>
                    <strong>{e.titre}</strong>{#if e.detail}{' '}<span class="petit">· {e.detail}</span>{/if}
                    <div class="petit">
                      {e.lignes.map((l) => (l.quantite > 1 ? `${l.libelle} × ${l.quantite}` : l.libelle)).join(', ')}
                    </div>
                  </td>
                  <td>{date(e.date)}</td>
                  <td class="nombre mono">{montant(e.total, monnaie)}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {:else}
        <p class="petit">Rien en attente pour ce patient. Vous pouvez ajouter un acte ci-dessous.</p>
      {/if}
    </section>
  {/if}

  <section class="pile">
    <h3>{proForma ? 'Lignes du devis' : 'Ajouter un acte'}</h3>
    <div class="choix-patient">
      <input id="c-tarif" type="search" placeholder="Code ou nom : pansement, NFS, consultation…" autocomplete="off" bind:value={q} oninput={frappe} />
      {#if q.trim().length >= 2}
        <ul class="suggestions" role="listbox">
          {#each tarifs as t (t.type + t.id)}
            <li>
              <button type="button" class="suggestion" onclick={() => ajouter(t)}>
                <strong>{t.libelle}</strong>
                {#if t.code}<span class="mono petit">{t.code}</span>{/if}
                <span class="petit">{t.famille} · {montant(t.prix, monnaie)}</span>
              </button>
            </li>
          {:else}
            <li class="petit vide">Rien trouvé. Les actes et leurs prix se règlent dans Paramètres, Consultations et tarifs.</li>
          {/each}
        </ul>
      {/if}
    </div>
    {#if ajouts.length}
      <div class="tableau">
        <table>
          <thead><tr><th>Acte</th><th class="nombre">Prix</th><th class="nombre">Quantité</th><th class="nombre">Montant</th><th></th></tr></thead>
          <tbody>
            {#each ajouts as a, i (a.type + a.id)}
              <tr>
                <td>{a.libelle} {#if a.code}<span class="mono petit">{a.code}</span>{/if}</td>
                <td class="nombre mono">{montant(a.prix, monnaie)}</td>
                <td class="nombre"><input class="quantite nombre" type="number" min="1" aria-label="Quantité de {a.libelle}" bind:value={a.quantite} /></td>
                <td class="nombre mono">{montant(a.prix * (Number(a.quantite) || 0), monnaie)}</td>
                <td><button class="discret petit-bouton" onclick={() => ajouts.splice(i, 1)}>Retirer</button></td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </section>

  <section class="carte totaux-facture">
    <div class="pile" style="gap:0.75rem">
      <div class="grille-champs">
        <label class="champ">
          Remise
          <span class="avec-unite">
            <input id="c-remise" class="nombre" inputmode="decimal" bind:value={remiseSaisie} placeholder="0" />
            <select aria-label="Remise en" bind:value={remiseEn} style="width:auto">
              <option value="pourcent">%</option>
              <option value="montant">{monnaie}</option>
            </select>
          </span>
          <span class="aide">{directeur ? 'Le directeur peut accorder toute remise.' : `Jusqu'à ${remiseMax} % sans le directeur.`}</span>
        </label>
        {#if remise > 0}
          <label class="champ">Motif de la remise <input id="c-motif-remise" bind:value={motifRemise} placeholder="Indigent, personnel…" required /></label>
        {/if}
      </div>
      {#if patient?.organisme}
        <label class="case"><input type="checkbox" bind:checked={sansOrganisme} /> Le patient paie tout (sans {patient.organisme})</label>
      {/if}
      {#if tropDeRemise}<p class="alerte" style="margin:0">Au-delà de {remiseMax} % de remise, demandez au directeur.</p>{/if}
    </div>
    <dl class="recap">
      <dt>Total</dt><dd class="mono">{montant(total, monnaie)}</dd>
      {#if remise > 0}<dt>Remise</dt><dd class="mono">− {montant(remise, monnaie)}</dd>{/if}
      {#if taux}<dt>Part {patient.organisme} ({taux} %)</dt><dd class="mono">− {montant(partOrganisme, monnaie)}</dd>{/if}
      <dt class="fort">{proForma ? 'Montant du devis' : 'À payer par le patient'}</dt><dd class="mono total">{montant(partPatient, monnaie)}</dd>
    </dl>
  </section>

  {#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}
  <div class="actions-formulaire">
    <button onclick={creer} disabled={envoi || lignes.length === 0 || tropDeRemise || (remise > 0 && !motifRemise.trim())}>
      {envoi ? 'Enregistrement…' : proForma ? 'Créer la pro forma' : 'Créer la facture'}
    </button>
    <button class="discret" onclick={onRetour}>Annuler</button>
  </div>
</div>
