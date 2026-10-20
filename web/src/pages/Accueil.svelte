<script>
  let { moi } = $props();
</script>

<div class="pile">
  <h1>Bonjour {moi.utilisateur.nomComplet}</h1>
  <p class="sous-titre">Voici les parties de kassMedical+ auxquelles votre rôle donne accès.</p>
</div>

<div class="grille">
  {#each moi.modules as m (m.id)}
    <a class="carte tuile" href="#/module/{m.id}">
      <h3>{m.titre}</h3>
      <p>{m.description}</p>
    </a>
  {:else}
    <p>Aucun module n'est disponible pour votre rôle.</p>
  {/each}
</div>
