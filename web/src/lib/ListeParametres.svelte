<script>
  import { api } from './api.js';

  // Une liste de paramétrage (services, salles, tarifs, organismes) :
  // tableau + formulaire d'ajout ou de modification. Rien n'est effacé :
  // on désactive.
  let {
    titre,
    aide = '',
    liste, // nom de la liste dans l'adresse de l'API
    elements,
    colonnes, // [{ titre, valeur: (e) => texte, nombre }]
    champs, // [{ cle, libelle, type: 'texte' | 'nombre' | 'choix', options, aide }]
    nouveau, // () => élément vide
    libelleAjout,
    onModifie,
    onErreur,
  } = $props();

  let formulaire = $state(null);
  let erreur = $state('');
  let envoi = $state(false);

  function ouvrir(element) {
    erreur = '';
    formulaire = element ? { ...element } : nouveau();
  }

  async function enregistrer(ev) {
    ev.preventDefault();
    erreur = '';
    envoi = true;
    try {
      await api.enregistrer(liste, formulaire);
      formulaire = null;
      await onModifie();
    } catch (e) {
      if (!onErreur(e)) erreur = e.message;
    } finally {
      envoi = false;
    }
  }

  async function basculer(element) {
    try {
      await api.enregistrer(liste, { ...element, actif: !element.actif });
      await onModifie();
    } catch (e) {
      if (!onErreur(e)) erreur = e.message;
    }
  }
</script>

<section class="pile">
  <div class="entete">
    <div class="pile">
      <h2>{titre}</h2>
      {#if aide}<p class="petit">{aide}</p>{/if}
    </div>
    {#if !formulaire}<button class="secondaire" onclick={() => ouvrir(null)}>{libelleAjout}</button>{/if}
  </div>

  {#if erreur && !formulaire}<p class="alerte" role="alert">{erreur}</p>{/if}

  {#if formulaire}
    <form class="panneau" onsubmit={enregistrer}>
      <h3>{formulaire.id ? 'Modifier' : libelleAjout}</h3>
      {#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}
      <div class="grille-champs">
        {#each champs as c (c.cle)}
          <label class="champ">
            {c.libelle}
            {#if c.type === 'nombre'}
              <input id="{liste}-{c.cle}" type="number" min="0" max={c.max} step="1" bind:value={formulaire[c.cle]} required />
            {:else if c.type === 'choix'}
              <select id="{liste}-{c.cle}" bind:value={formulaire[c.cle]}>
                {#each c.options as o (o.valeur)}
                  <option value={o.valeur}>{o.libelle}</option>
                {/each}
              </select>
            {:else}
              <input id="{liste}-{c.cle}" bind:value={formulaire[c.cle]} required={c.obligatoire} />
            {/if}
            {#if c.aide}<span class="aide">{c.aide}</span>{/if}
          </label>
        {/each}
      </div>
      <label class="case"><input id="{liste}-actif" type="checkbox" bind:checked={formulaire.actif} /> Actif</label>
      <div class="rangee">
        <button type="submit" disabled={envoi}>{envoi ? 'Enregistrement…' : 'Enregistrer'}</button>
        <button type="button" class="discret" onclick={() => (formulaire = null)}>Annuler</button>
      </div>
    </form>
  {/if}

  <div class="tableau">
    <table>
      <thead>
        <tr>
          {#each colonnes as c (c.titre)}<th class:nombre={c.nombre}>{c.titre}</th>{/each}
          <th>État</th>
          <th><span class="etiquette" style="visibility:hidden">Actions</span></th>
        </tr>
      </thead>
      <tbody>
        {#each elements as e (e.id)}
          <tr class:inactive={!e.actif}>
            {#each colonnes as c (c.titre)}<td class:nombre={c.nombre}>{c.valeur(e)}</td>{/each}
            <td><span class="puce {e.actif ? 'actif' : 'inactif'}">{e.actif ? 'Actif' : 'Désactivé'}</span></td>
            <td class="actions">
              <button class="discret petit-bouton" onclick={() => ouvrir(e)}>Modifier</button>
              <button class="discret petit-bouton" onclick={() => basculer(e)}>{e.actif ? 'Désactiver' : 'Réactiver'}</button>
            </td>
          </tr>
        {:else}
          <tr><td colspan={colonnes.length + 2} class="vide">Rien pour l'instant.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
</section>
