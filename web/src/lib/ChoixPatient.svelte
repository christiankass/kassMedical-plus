<script>
  import { api, age } from './api.js';

  // Recherche d'un patient avec liste de suggestions. `patient` vaut le
  // résumé choisi ({ id, numero, nomComplet, … }) ou null.
  let { patient = $bindable(null), id = 'choix-patient', onErreur = () => false, chercher = api.patients.chercher } = $props();

  let q = $state('');
  let resultats = $state([]);
  let ouvert = $state(false);
  let minuterie;

  function frappe() {
    clearTimeout(minuterie);
    if (q.trim().length < 2) {
      resultats = [];
      return;
    }
    minuterie = setTimeout(async () => {
      try {
        resultats = (await chercher(q.trim())).slice(0, 8);
        ouvert = true;
      } catch (e) {
        onErreur(e);
      }
    }, 200);
  }

  function choisir(p) {
    patient = p;
    q = '';
    resultats = [];
    ouvert = false;
  }
</script>

{#if patient}
  <div class="patient-choisi">
    <div>
      <strong>{patient.nomComplet}</strong>
      <span class="mono petit">{patient.numero}</span>
      {#if patient.age !== undefined}<span class="petit">· {age(patient.age)}</span>{/if}
    </div>
    <button type="button" class="discret petit-bouton" onclick={() => (patient = null)}>Changer</button>
  </div>
{:else}
  <div class="choix-patient">
    <input
      {id}
      type="search"
      placeholder="Nom, numéro de dossier ou téléphone"
      autocomplete="off"
      bind:value={q}
      oninput={frappe}
      onfocus={() => (ouvert = resultats.length > 0)}
    />
    {#if ouvert && q.trim().length >= 2}
      <ul class="suggestions" role="listbox">
        {#each resultats as p (p.id)}
          <li>
            <button type="button" class="suggestion" onclick={() => choisir(p)}>
              <strong>{p.nomComplet}</strong>
              <span class="mono petit">{p.numero}</span>
              <span class="petit">{age(p.age)}{p.telephone ? ` · ${p.telephone}` : ''}</span>
            </button>
          </li>
        {:else}
          <li class="petit vide">Aucun patient trouvé. Enregistrez-le d'abord dans « Patients ».</li>
        {/each}
      </ul>
    {/if}
  </div>
{/if}
