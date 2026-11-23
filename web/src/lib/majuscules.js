// Action Svelte : ce qu'on tape dans le champ s'écrit en MAJUSCULES.
// Elle passe avant bind:value (écoute en phase de capture), donc la
// valeur liée est déjà en majuscules, et le curseur reste à sa place.
export function majuscules(champ) {
  const surSaisie = () => {
    const haut = champ.value.toUpperCase();
    if (haut === champ.value) return;
    const debut = champ.selectionStart;
    const fin = champ.selectionEnd;
    champ.value = haut;
    if (debut !== null) champ.setSelectionRange(debut, fin);
  };
  champ.addEventListener('input', surSaisie, { capture: true });
  return { destroy: () => champ.removeEventListener('input', surSaisie, { capture: true }) };
}
