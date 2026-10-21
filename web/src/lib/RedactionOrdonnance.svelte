<script>
  import { api } from './api.js';

  // Ordonnance de la consultation. Le médecin choisit un produit de la
  // pharmacie (avec son stock) ou écrit un médicament hors catalogue.
  // Chaque ligne s'enregistre toute seule dès qu'elle est complète.
  let { consultationId, ordonnance, modifiable, onChange, onErreur } = $props();

  let lignes = $state((ordonnance?.lignes ?? []).map(copie));
  let etat = $state(''); // '', 'attente', 'envoi', 'ok'
  let minuterie;
  let dernier = JSON.stringify(versServeur(lignes));

  function copie(l) {
    return {
      produitId: l.produitId,
      libelle: l.libelle,
      posologie: l.posologie,
      voie: l.voie,
      duree: l.duree,
      quantite: l.quantite || '',
      unite: l.unite,
      stock: l.stock,
    };
  }

  function versServeur(liste) {
    return liste.map((l) => ({
      produitId: l.produitId,
      libelle: l.libelle,
      posologie: l.posologie,
      voie: l.voie,
      duree: l.duree,
      quantite: Number(l.quantite) || 0,
    }));
  }

  // Une ligne est complète avec sa posologie, et sa quantité pour un
  // produit de la pharmacie.
  const incomplete = (l) => !l.posologie.trim() || (l.produitId && !(Number(l.quantite) > 0));
  let aCompleter = $derived(lignes.filter(incomplete).length);

  function modifie() {
    etat = 'attente';
    clearTimeout(minuterie);
    minuterie = setTimeout(sauver, 900);
  }

  async function sauver() {
    clearTimeout(minuterie);
    if (lignes.some(incomplete)) {
      etat = 'attente';
      return;
    }
    const corps = versServeur($state.snapshot(lignes));
    const json = JSON.stringify(corps);
    if (json === dernier) {
      etat = 'ok';
      return;
    }
    etat = 'envoi';
    try {
      const o = await api.consultations.ordonnance(consultationId, corps);
      dernier = json;
      etat = 'ok';
      onChange?.(o);
    } catch (e) {
      etat = 'attente';
      onErreur(e);
    }
  }

  // Avant la clôture : tout doit être complet et enregistré.
  export async function finaliser() {
    if (lignes.some(incomplete)) return false;
    await sauver();
    return etat === 'ok' || lignes.length === 0;
  }

  // ---------- Recherche ----------
  let q = $state('');
  let resultats = $state([]);
  let actif = $state(0);
  let recherche;

  function frappe() {
    clearTimeout(recherche);
    actif = 0;
    if (!q.trim()) {
      resultats = [];
      return;
    }
    recherche = setTimeout(async () => {
      try {
        resultats = await api.consultations.produits(q.trim());
      } catch (e) {
        onErreur(e);
      }
    }, 150);
  }

  const libelle = (p) => [p.nom, p.dosage, p.forme].filter(Boolean).join(' ');
  let propositions = $derived(
    q.trim() ? [...resultats, { libre: true, libelle: q.trim().replace(/\s+/g, ' ') }] : [],
  );

  function ajouter(p) {
    q = '';
    resultats = [];
    if (!p.libre && lignes.some((l) => l.produitId === p.id)) return;
    lignes.push(
      p.libre
        ? { produitId: null, libelle: p.libelle, posologie: '', voie: '', duree: '', quantite: '' }
        : { produitId: p.id, libelle: libelle(p), posologie: '', voie: '', duree: '', quantite: '', unite: p.unite, stock: p.stock },
    );
    etat = 'attente';
    // Le curseur va directement à la posologie de la nouvelle ligne.
    setTimeout(() => document.getElementById(`o-poso-${lignes.length - 1}`)?.focus(), 0);
  }

  function retirer(i) {
    lignes.splice(i, 1);
    modifie();
  }

  function clavier(ev) {
    if (!propositions.length) return;
    if (ev.key === 'ArrowDown') {
      ev.preventDefault();
      actif = (actif + 1) % propositions.length;
    } else if (ev.key === 'ArrowUp') {
      ev.preventDefault();
      actif = (actif - 1 + propositions.length) % propositions.length;
    } else if (ev.key === 'Enter') {
      ev.preventDefault();
      ajouter(propositions[actif]);
    } else if (ev.key === 'Escape') {
      q = '';
      resultats = [];
    }
  }

  const voies = ['', 'orale', 'IV', 'IM', 'SC', 'rectale', 'cutanée', 'inhalée', 'oculaire', 'vaginale'];
  const statuts = {
    a_delivrer: ['info', 'Envoyée à la pharmacie'],
    delivree: ['actif', 'Délivrée'],
    partielle: ['gravite-moderee', 'Délivrée en partie'],
    non_delivree: ['inactif', 'Non délivrée'],
    hors_pharmacie: ['inactif', 'À acheter hors de la clinique'],
  };
</script>

{#if modifiable}
  {#if lignes.length}
    <ol class="ordonnance-lignes">
      {#each lignes as l, i (i)}
        <li class:a-completer={incomplete(l)}>
          <div class="rangee" style="justify-content:space-between">
            <strong>{l.libelle}</strong>
            <span class="rangee" style="gap:0.4rem">
              {#if !l.produitId}
                <span class="puce inactif">Hors pharmacie</span>
              {:else if l.stock === 0}
                <span class="puce gravite-severe">Rupture à la pharmacie</span>
              {:else if l.stock < (Number(l.quantite) || 0)}
                <span class="puce gravite-moderee">{l.stock} {l.unite} en stock</span>
              {/if}
              <button type="button" class="discret petit-bouton" aria-label="Retirer {l.libelle}" onclick={() => retirer(i)}>Retirer</button>
            </span>
          </div>
          <div class="grille-ordonnance">
            <label class="champ">
              Posologie
              <input id="o-poso-{i}" bind:value={l.posologie} oninput={modifie} placeholder="1 comprimé 3 fois par jour" />
            </label>
            <label class="champ">
              Voie
              <select bind:value={l.voie} onchange={modifie}>
                {#each voies as v (v)}<option value={v}>{v || '—'}</option>{/each}
              </select>
            </label>
            <label class="champ">Durée <input bind:value={l.duree} oninput={modifie} placeholder="5 jours" /></label>
            {#if l.produitId}
              <label class="champ">
                Quantité ({l.unite})
                <input type="number" min="1" inputmode="numeric" bind:value={l.quantite} oninput={modifie} />
              </label>
            {/if}
          </div>
        </li>
      {/each}
    </ol>
  {:else}
    <p class="petit">Aucun médicament prescrit.</p>
  {/if}

  <div class="choix-patient">
    <input
      id="recherche-produit"
      type="search"
      autocomplete="off"
      placeholder="Ajouter un médicament : amoxicilline, paracétamol…"
      aria-label="Chercher un médicament"
      bind:value={q}
      oninput={frappe}
      onkeydown={clavier}
    />
    {#if propositions.length}
      <ul class="suggestions" role="listbox">
        {#each propositions as p, i (p.libre ? 'libre' : p.id)}
          <li>
            <button type="button" class="suggestion" class:actif={i === actif} onclick={() => ajouter(p)}>
              {#if p.libre}
                <span>Hors catalogue : <strong>« {p.libelle} »</strong> (le patient l'achète ailleurs)</span>
              {:else}
                <span>{libelle(p)}</span>
                {#if p.stock > 0}
                  <span class="petit">{p.stock} {p.unite} en stock</span>
                {:else}
                  <span class="puce gravite-severe">Rupture</span>
                {/if}
              {/if}
            </button>
          </li>
        {/each}
      </ul>
    {/if}
  </div>
  <p class="petit" aria-live="polite">
    {#if aCompleter}
      {aCompleter === 1 ? 'Une ligne est' : `${aCompleter} lignes sont`} à compléter (posologie{lignes.some((l) => l.produitId) ? ', quantité' : ''}).
    {:else if etat === 'envoi'}
      Enregistrement…
    {:else if etat === 'ok'}
      Ordonnance enregistrée. Elle partira à la pharmacie à la clôture.
    {/if}
  </p>
{:else if ordonnance}
  <div class="rangee" style="justify-content:space-between">
    {#if statuts[ordonnance.statut]}
      <span class="puce {statuts[ordonnance.statut][0]}">{statuts[ordonnance.statut][1]}</span>
    {:else}
      <span></span>
    {/if}
    <a class="bouton secondaire petit-bouton" href="#/imprimer/ordonnance/{ordonnance.id}" target="_blank" rel="noopener">Imprimer l'ordonnance</a>
  </div>
  <ol class="ordonnance-lignes">
    {#each ordonnance.lignes as l (l.id)}
      <li>
        <strong>{l.libelle}</strong>
        <span>{[l.posologie, l.voie && `voie ${l.voie}`, l.duree && `pendant ${l.duree}`].filter(Boolean).join(', ')}</span>
        {#if l.produitId}
          <span class="petit">Quantité : {l.quantite} {l.unite}{ordonnance.delivreeLe ? `, délivrée : ${l.quantiteDelivree}` : ''}</span>
        {:else}
          <span class="petit">Hors pharmacie</span>
        {/if}
      </li>
    {/each}
  </ol>
{:else}
  <p class="petit">Aucun médicament prescrit.</p>
{/if}
