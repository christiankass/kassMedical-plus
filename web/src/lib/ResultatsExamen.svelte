<script>
  // Résultats d'un examen rendu : valeurs avec leurs normales (les
  // anormales en évidence), conclusion ou compte rendu, images.
  // urlImage(image) donne l'adresse d'une image (elle dépend de qui lit).
  let { rendu, type = 'labo', urlImage } = $props();

  const signes = { haut: '↑', bas: '↓', anormal: '!' };
  const libelles = { haut: 'au-dessus de la normale', bas: 'en dessous de la normale', anormal: 'anormal' };
</script>

{#if rendu.resultats.length}
  <div class="tableau">
    <table class="resultats">
      <thead><tr><th>Paramètre</th><th class="nombre">Résultat</th><th>Unité</th><th>Valeurs normales</th></tr></thead>
      <tbody>
        {#each rendu.resultats as r (r.parametre)}
          <tr class:hors-norme={r.anormal}>
            <td>{r.parametre}</td>
            <td class="nombre mono">
              {r.valeur}
              {#if r.anormal}<span class="signe" title={libelles[r.anormal]}>{signes[r.anormal]}<span class="visuellement-cache"> ({libelles[r.anormal]})</span></span>{/if}
            </td>
            <td class="petit">{r.unite}</td>
            <td class="mono petit">{r.normale}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
{#if rendu.commentaire}
  <div>
    <span class="etiquette">{type === 'imagerie' ? 'Compte rendu' : 'Conclusion'}</span>
    <p class="texte-lu" style="white-space:pre-wrap;margin:0.2rem 0 0">{rendu.commentaire}</p>
  </div>
{/if}
{#if rendu.images?.length && urlImage}
  <div class="vignettes">
    {#each rendu.images as im (im.id)}
      <a href={urlImage(im)} target="_blank" rel="noopener" class="vignette">
        {#if im.type.startsWith('image/')}<img src={urlImage(im)} alt={im.nomFichier} loading="lazy" />{:else}<span>PDF</span>{/if}
        <span class="petit">{im.nomFichier}</span>
      </a>
    {/each}
  </div>
{/if}
