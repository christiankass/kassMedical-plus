<script>
  // Puce d'état (petit badge arrondi avec un point de couleur).
  // ton : 'info' | 'succes' | 'attention' | 'critique' | 'neutre'.
  // Les couleurs ont le même sens dans toute l'application.
  let { ton = 'neutre', class: classe = '', children } = $props();

  const tons = {
    info: 'bg-info-pale text-info',
    succes: 'bg-succes-pale text-succes',
    attention: 'bg-attention-pale text-attention',
    critique: 'bg-critique-pale text-critique',
    neutre: 'bg-surface-2 text-encre-2',
  };
</script>

<span class="puce {tons[ton] ?? tons.neutre} {classe}">{@render children?.()}</span>
