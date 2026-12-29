<script>
  // Carte claire du design system : fond surface, trait fin, ombre douce.
  // - href : toute la carte devient un lien (bord bleu au survol) ;
  // - element : balise à utiliser sinon (div, section, article…) ;
  // - large : plus d'espace entre les blocs (carte qui contient un tableau).
  // Les autres attributs (aria-*, id…) sont passés à la balise.
  let { href = undefined, element = 'div', large = false, class: classe = '', children, ...autres } = $props();

  let classes = $derived(
    [
      'grid min-w-0 content-start rounded-xl border border-trait bg-surface px-5 py-[1.1rem] text-encre no-underline shadow-carte',
      large ? 'gap-3' : 'gap-[0.35rem]',
      href ? 'hover:border-accent' : '',
      classe,
    ].join(' '),
  );
</script>

{#if href}
  <a {href} class={classes} {...autres}>{@render children?.()}</a>
{:else}
  <svelte:element this={element} class={classes} {...autres}>{@render children?.()}</svelte:element>
{/if}
