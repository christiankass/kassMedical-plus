<script>
  import { api } from './api.js';

  // Recherche d'un produit du catalogue de la pharmacie (nom, générique,
  // code ou famille), au clavier ou à la souris.
  let { id = 'choix-produit', placeholder = 'Chercher un produit : nom, code, famille…', avecStock = true, onChoisir, onErreur } = $props();

  let q = $state('');
  let resultats = $state([]);
  let actif = $state(0);
  let minuterie;

  function frappe() {
    clearTimeout(minuterie);
    actif = 0;
    if (!q.trim()) {
      resultats = [];
      return;
    }
    minuterie = setTimeout(async () => {
      try {
        resultats = (await api.pharmacie.produits(q.trim())).slice(0, 15);
      } catch (e) {
        onErreur?.(e);
      }
    }, 150);
  }

  function choisir(p) {
    q = '';
    resultats = [];
    onChoisir(p);
  }

  function clavier(ev) {
    if (!resultats.length) return;
    if (ev.key === 'ArrowDown') {
      ev.preventDefault();
      actif = (actif + 1) % resultats.length;
    } else if (ev.key === 'ArrowUp') {
      ev.preventDefault();
      actif = (actif - 1 + resultats.length) % resultats.length;
    } else if (ev.key === 'Enter') {
      ev.preventDefault();
      choisir(resultats[actif]);
    } else if (ev.key === 'Escape') {
      q = '';
      resultats = [];
    }
  }

  export const libelle = (p) => [p.nom, p.dosage, p.forme].filter(Boolean).join(' ');
</script>

<div class="choix-patient">
  <input {id} type="search" autocomplete="off" {placeholder} aria-label={placeholder} bind:value={q} oninput={frappe} onkeydown={clavier} />
  {#if q.trim() && resultats.length}
    <ul class="suggestions" role="listbox">
      {#each resultats as p, i (p.id)}
        <li>
          <button type="button" class="suggestion" class:actif={i === actif} onclick={() => choisir(p)}>
            <span class="mono petit">{p.code}</span>
            <span>{libelle(p)}</span>
            {#if avecStock}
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
  {:else if q.trim().length > 1 && !resultats.length}
    <ul class="suggestions"><li class="vide petit">Aucun produit trouvé dans le catalogue.</li></ul>
  {/if}
</div>
