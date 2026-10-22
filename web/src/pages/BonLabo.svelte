<script>
  import { onMount } from 'svelte';
  import { api, age, dateHeure, montant } from '../lib/api.js';
  import ResultatsExamen from '../lib/ResultatsExamen.svelte';

  // Un bon : les examens d'une consultation. On le prend en charge (numéro
  // et étiquettes), on saisit les résultats puis on les valide.
  let { consultationId, type, monnaie, onRetour, onErreur } = $props();

  let b = $state(null);
  let valeurs = $state({}); // analyseId -> { paramètre -> valeur }
  let commentaires = $state({}); // analyseId -> texte
  let erreur = $state('');
  let message = $state('');
  let envoi = $state(false);
  let modifie = $state(false);

  onMount(charger);

  async function charger() {
    try {
      remplir((await api.laboratoire.bon(consultationId, type)).bon);
    } catch (e) {
      onErreur(e);
    }
  }

  // remplir reprend les valeurs déjà enregistrées.
  function remplir(bon) {
    b = bon;
    const v = {};
    const c = {};
    for (const l of bon.lignes) {
      if (!l.analyseId) continue;
      v[l.analyseId] = Object.fromEntries(l.resultats.map((r) => [r.parametre, r.valeur]));
      c[l.analyseId] = l.commentaire;
    }
    valeurs = v;
    commentaires = c;
    modifie = false;
  }

  let aSaisir = $derived(b?.lignes.filter((l) => l.etat === 'en_cours' || l.etat === 'a_valider') ?? []);
  let aPrendre = $derived(b?.lignes.filter((l) => l.etat === 'a_prendre') ?? []);
  let valides = $derived(b?.lignes.filter((l) => l.etat === 'valide') ?? []);
  let total = $derived(b?.lignes.reduce((s, l) => s + (l.analyseId ? l.prix : 0), 0) ?? 0);

  async function agir(action, texte) {
    erreur = message = '';
    envoi = true;
    try {
      remplir(await action());
      if (texte) message = texte;
      return true;
    } catch (e) {
      if (e.statut === 401) onErreur(e);
      else erreur = e.message;
      return false;
    } finally {
      envoi = false;
    }
  }

  const prendre = () =>
    agir(
      () => api.laboratoire.prendre(consultationId, type),
      type === 'labo' ? 'Pris en charge. Imprimez les étiquettes pour les tubes.' : 'Pris en charge.',
    );

  function saisies() {
    return aSaisir.map((l) => ({ analyseId: l.analyseId, valeurs: valeurs[l.analyseId] ?? {}, commentaire: commentaires[l.analyseId] ?? '' }));
  }
  const enregistrer = () => agir(() => api.laboratoire.resultats(consultationId, type, saisies(), false), 'Résultats enregistrés.');
  const valider = () =>
    agir(
      () => api.laboratoire.resultats(consultationId, type, saisies(), true),
      'Résultats validés : le médecin les voit dans la consultation et dans le dossier du patient.',
    );

  // Contrôle en direct, comme le serveur : hors normes en évidence.
  function ecart(p, v) {
    v = (v ?? '').trim();
    if (!v) return '';
    if (p.choix.length) return p.normal && v !== p.normal ? 'anormal' : '';
    if (p.min == null && p.max == null) return '';
    const n = Number(v.replace(/\s/g, '').replace(',', '.'));
    if (!Number.isFinite(n)) return 'invalide';
    if (p.min != null && n < p.min) return 'bas';
    if (p.max != null && n > p.max) return 'haut';
    return '';
  }
  const nombre = (n) => String(n).replace('.', ',');
  function normale(p) {
    if (p.choix.length) return p.normal;
    if (p.min != null && p.max != null) return `${nombre(p.min)} – ${nombre(p.max)}`;
    if (p.max != null) return `< ${nombre(p.max)}`;
    if (p.min != null) return `> ${nombre(p.min)}`;
    return '';
  }
  const signes = { haut: '↑ haut', bas: '↓ bas', anormal: 'anormal', invalide: 'pas un nombre' };

  // ---------- Images (imagerie) ----------
  let envoiImage = $state(null);
  async function ajouterImages(l, ev) {
    const fichiers = [...ev.currentTarget.files];
    ev.currentTarget.value = '';
    erreur = '';
    for (const f of fichiers) {
      envoiImage = l.analyseId;
      try {
        await api.laboratoire.ajouterImage(l.analyseId, f);
      } catch (e) {
        erreur = `${f.name} : ${e.message}`;
        break;
      } finally {
        envoiImage = null;
      }
    }
    await rafraichir();
  }
  async function retirerImage(l, im) {
    try {
      await api.laboratoire.retirerImage(l.analyseId, im.id);
    } catch (e) {
      erreur = e.message;
    }
    await rafraichir();
  }
  // rafraichir relit le bon sans perdre la saisie en cours.
  async function rafraichir() {
    const v = valeurs;
    const c = commentaires;
    const m = modifie;
    await charger();
    if (m) {
      valeurs = { ...valeurs, ...v };
      commentaires = { ...commentaires, ...c };
      modifie = true;
    }
  }
  const urlImage = (l) => (im) => `/api/laboratoire/analyses/${l.analyseId}/images/${im.id}`;
</script>

{#if b}
  <section class="panneau">
    <div class="entete">
      <div class="pile">
        <h2>{b.patient.nomComplet}</h2>
        <p class="petit" style="margin:0">
          Dossier {b.patient.numero} · {b.patient.sexe === 'F' ? 'Femme' : 'Homme'}{b.patient.age >= 0 ? `, ${age(b.patient.age)}` : ''}
          · demandé par {b.medecin}, {dateHeure(b.demandeLe)}
        </p>
      </div>
      {#if b.numero}
        <div class="numero-labo">
          <span class="etiquette">N° {type === 'labo' ? 'labo' : 'imagerie'}</span>
          <span class="mono">{b.numero}</span>
        </div>
      {/if}
    </div>

    {#if erreur}<p class="alerte" role="alert" style="margin:0">{erreur}</p>{/if}
    {#if message}<p class="succes" role="status" style="margin:0">{message}</p>{/if}

    {#if aPrendre.length}
      <div class="a-prendre">
        <div class="pile" style="gap:0.4rem">
          <strong>{aPrendre.length === b.lignes.length ? 'Examens demandés' : 'Nouveaux examens demandés'}</strong>
          <ul class="liste-examens">
            {#each aPrendre as l (l.demandeId)}
              <li>
                {l.libelle}
                {#if l.urgent}<span class="puce urgent">Urgent</span>{/if}
                {#if l.note}<span class="petit"> · {l.note}</span>{/if}
              </li>
            {/each}
          </ul>
        </div>
        <button disabled={envoi} onclick={prendre}>{envoi ? 'Prise en charge…' : 'Prendre en charge'}</button>
      </div>
    {/if}

    {#each aSaisir as l (l.analyseId)}
      <article class="saisie-examen">
        <header class="rangee" style="justify-content:space-between">
          <h3>{l.libelle} {#if l.urgent}<span class="puce urgent">Urgent</span>{/if}</h3>
          <span class="puce {l.etat === 'a_valider' ? 'imagerie' : 'gravite-moderee'}">{l.etat === 'a_valider' ? 'À valider' : 'En attente de résultat'}</span>
        </header>
        {#if l.note}<p class="petit" style="margin:0"><strong>Renseignements du médecin :</strong> {l.note}</p>{/if}

        {#if type === 'labo'}
          <div class="tableau">
            <table class="saisie">
              <thead><tr><th>Paramètre</th><th>Résultat</th><th>Unité</th><th>Valeurs normales</th><th></th></tr></thead>
              <tbody>
                {#each l.parametres as p (p.nom)}
                  {@const e = ecart(p, valeurs[l.analyseId]?.[p.nom])}
                  <tr class:hors-norme={e && e !== 'invalide'}>
                    <td><label for="v-{l.analyseId}-{p.nom}">{p.nom}</label></td>
                    <td>
                      {#if p.choix.length}
                        <select id="v-{l.analyseId}-{p.nom}" bind:value={valeurs[l.analyseId][p.nom]} onchange={() => (modifie = true)}>
                          <option value="">—</option>
                          {#each p.choix as c (c)}<option value={c}>{c}</option>{/each}
                        </select>
                      {:else if p.min != null || p.max != null || p.unite}
                        <input id="v-{l.analyseId}-{p.nom}" class="mono valeur" inputmode="decimal" autocomplete="off" bind:value={valeurs[l.analyseId][p.nom]} oninput={() => (modifie = true)} />
                      {:else}
                        <input id="v-{l.analyseId}-{p.nom}" class="valeur-texte" autocomplete="off" bind:value={valeurs[l.analyseId][p.nom]} oninput={() => (modifie = true)} />
                      {/if}
                    </td>
                    <td class="petit">{p.unite}</td>
                    <td class="mono petit">{normale(p)}</td>
                    <td class="ecart" aria-live="polite">{#if e}<span class:invalide={e === 'invalide'}>{signes[e]}</span>{/if}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
          <label class="champ">Conclusion (facultatif) <textarea rows="2" bind:value={commentaires[l.analyseId]} oninput={() => (modifie = true)}></textarea></label>
        {:else}
          <label class="champ">
            Compte rendu
            <textarea rows="7" bind:value={commentaires[l.analyseId]} oninput={() => (modifie = true)} placeholder="Technique, résultats, conclusion…"></textarea>
          </label>
          <div class="pile" style="gap:0.5rem">
            <span class="etiquette">Images</span>
            {#if l.images.length}
              <div class="vignettes">
                {#each l.images as im (im.id)}
                  <div class="vignette">
                    <a href={urlImage(l)(im)} target="_blank" rel="noopener">
                      {#if im.type.startsWith('image/')}<img src={urlImage(l)(im)} alt={im.nomFichier} loading="lazy" />{:else}<span>PDF</span>{/if}
                    </a>
                    <span class="petit">{im.nomFichier}</span>
                    <button type="button" class="discret petit-bouton" onclick={() => retirerImage(l, im)}>Retirer</button>
                  </div>
                {/each}
              </div>
            {/if}
            <label class="bouton secondaire petit-bouton" style="justify-self:start">
              {envoiImage === l.analyseId ? 'Envoi…' : 'Ajouter des images'}
              <input type="file" accept="image/png,image/jpeg,image/webp,application/pdf" multiple class="visuellement-cache" onchange={(ev) => ajouterImages(l, ev)} />
            </label>
            <span class="petit">Photos ou captures de l'appareil (PNG, JPEG, WebP) ou PDF, 5 Mo au maximum chacune.</span>
          </div>
        {/if}
      </article>
    {/each}

    {#each valides as l (l.analyseId)}
      <article class="saisie-examen valide">
        <header class="rangee" style="justify-content:space-between">
          <h3>{l.libelle}</h3>
          <span class="puce actif">Validé</span>
        </header>
        <ResultatsExamen rendu={l} {type} urlImage={urlImage(l)} />
        <p class="petit" style="margin:0">Validé par {l.validePar}, {dateHeure(l.valideLe)}. Un résultat validé ne se modifie plus.</p>
      </article>
    {/each}

    <div class="rangee" style="justify-content:space-between">
      <div class="rangee">
        <button type="button" class="discret" onclick={onRetour}>Retour à la file</button>
        {#if b.numero}
          {#if type === 'labo'}
            <a class="bouton secondaire petit-bouton" href="#/imprimer/etiquettes/{consultationId}/{type}" target="_blank" rel="noopener">Imprimer les étiquettes</a>
          {/if}
          {#if valides.length}
            <a class="bouton secondaire petit-bouton" href="#/imprimer/resultats/{consultationId}/{type}" target="_blank" rel="noopener">Imprimer la fiche de résultats</a>
          {/if}
        {/if}
      </div>
      {#if aSaisir.length}
        <div class="rangee">
          <button type="button" class="secondaire" disabled={envoi} onclick={enregistrer}>Enregistrer</button>
          <button type="button" disabled={envoi} onclick={valider}>{envoi ? 'Envoi…' : 'Valider les résultats'}</button>
        </div>
      {/if}
    </div>
    {#if b.numero && total > 0 && monnaie}
      <p class="petit" style="margin:0">Montant des examens : {montant(total, monnaie)}, à encaisser à la caisse.</p>
    {/if}
    {#if aSaisir.length}
      <p class="petit" style="margin:0">
        « Enregistrer » garde la saisie pour plus tard. « Valider » envoie au médecin les examens dont le résultat est saisi ; ils ne se modifient plus ensuite.
      </p>
    {/if}
  </section>
{:else}
  <p>Chargement…</p>
{/if}
