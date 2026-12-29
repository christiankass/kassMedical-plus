<script>
  // Titre d'une carte : pastille d'icône + texte.
  import PastilleIcone from './PastilleIcone.svelte';

  let { icone, id = undefined, children } = $props();
</script>

<div class="flex items-center gap-[0.6rem] font-medium" {id}>
  <PastilleIcone nom={icone} />{@render children?.()}
</div>
