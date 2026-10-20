<script>
  import { api } from './api.js';

  // Diagnostics de la consultation : recherche dans la CIM-10 (par code
  // ou par mots), ou texte libre. Le premier est le diagnostic principal
  // tant qu'on n'en choisit pas un autre.
  let { diagnostics, modifiable, onChanger, onErreur } = $props();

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
        resultats = await api.consultations.cim10(q.trim());
      } catch (e) {
        onErreur(e);
      }
    }, 150);
  }

  // Les propositions : codes trouvés, puis le texte libre.
  let propositions = $derived(
    q.trim() ? [...resultats, { code: '', libelle: q.trim().replace(/\s+/g, ' '), libre: true }] : [],
  );

  function ajouter(d) {
    const deja = diagnostics.some((x) => (d.code ? x.code === d.code : !x.code && x.libelle.toLowerCase() === d.libelle.toLowerCase()));
    q = '';
    resultats = [];
    if (deja) return;
    onChanger([...diagnostics, { code: d.code, libelle: d.libelle, principal: diagnostics.length === 0 }]);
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

  const retirer = (i) => onChanger(diagnostics.filter((_, j) => j !== i));
  const principal = (i) => onChanger(diagnostics.map((d, j) => ({ ...d, principal: j === i })));
</script>

{#if diagnostics.length}
  <ol class="diagnostics">
    {#each diagnostics as d, i (d.code + d.libelle)}
      <li class:principal={d.principal}>
        <span class="code mono">{d.code || 'libre'}</span>
        <span class="libelle">{d.libelle}</span>
        {#if d.principal}
          <span class="puce info">Principal</span>
        {:else if modifiable}
          <button type="button" class="discret petit-bouton" onclick={() => principal(i)}>Rendre principal</button>
        {/if}
        {#if modifiable}
          <button type="button" class="discret petit-bouton" aria-label="Retirer {d.libelle}" onclick={() => retirer(i)}>Retirer</button>
        {/if}
      </li>
    {/each}
  </ol>
{:else}
  <p class="petit">Aucun diagnostic posé.</p>
{/if}

{#if modifiable}
  <div class="choix-patient">
    <input
      id="recherche-cim10"
      type="search"
      autocomplete="off"
      placeholder="Code (B50) ou mots (paludisme, angine…)"
      aria-label="Chercher un diagnostic CIM-10"
      bind:value={q}
      oninput={frappe}
      onkeydown={clavier}
    />
    {#if propositions.length}
      <ul class="suggestions" role="listbox">
        {#each propositions as p, i (p.code + p.libelle)}
          <li>
            <button type="button" class="suggestion" class:actif={i === actif} onclick={() => ajouter(p)}>
              {#if p.libre}
                <span>Ajouter en texte libre : <strong>« {p.libelle} »</strong></span>
              {:else}
                <span class="mono code-cim">{p.code}</span> <span>{p.libelle}</span>
              {/if}
            </button>
          </li>
        {/each}
      </ul>
    {/if}
  </div>
{/if}
