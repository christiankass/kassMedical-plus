<script>
  // Icône posée dans une pastille ronde bleu pâle (cartes du tableau de
  // bord, téléconsultation…). taille : 'm' (35 px), 'l' (40 px), 'xl' (44 px).
  import Icone from '../Icone.svelte';

  let { nom, taille = 'm', icone = 20 } = $props();
  const tailles = { m: 'size-[2.2rem]', l: 'size-10', xl: 'size-11' };
</script>

<span class="inline-flex flex-none items-center justify-center rounded-full bg-bleu-pale text-accent {tailles[taille]}">
  <Icone {nom} taille={icone} />
</span>
