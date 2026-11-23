// Tiret automatique pendant la saisie (espace patient).
// Le patient tape seulement les lettres et chiffres ; les tirets se
// placent tout seuls, en MAJUSCULES. Il peut aussi taper les tirets ou
// des espaces lui-même : ils sont remis au bon endroit.

// garder : lettres et chiffres seulement, en majuscules.
export function garder(texte) {
  return (texte ?? '').toUpperCase().replace(/[^A-Z0-9]/g, '');
}

// formaterCode : K7M2QX9P → K7M2-QX9P (8 caractères au plus).
export function formaterCode(texte) {
  const s = garder(texte).slice(0, 8);
  return s.length > 4 ? `${s.slice(0, 4)}-${s.slice(4)}` : s;
}

// Un numéro de dossier s'écrit MARQUE-ANNÉE-RANG : KM-2026-00412,
// TS1-2026-00001. La marque compte 2 à 5 caractères et commence par
// une lettre ; l'année a 4 chiffres (20..) ; le rang 5 chiffres.

// numeroEnCours, pendant la saisie : le tiret après la marque se place
// dès que l'année commence (« 20 »), puis après les 4 chiffres de l'année.
function numeroEnCours(texte) {
  const s = garder(texte).slice(0, 14);
  if (!/^[A-Z]/.test(s)) return s;
  for (let i = 2; i <= 5 && i < s.length; i++) {
    const reste = s.slice(i);
    if (!/^2(0|$)/.test(reste) || !/^\d*$/.test(reste)) continue;
    if (reste.length < 2 && i < s.length - 1) continue;
    const annee = reste.slice(0, 4);
    const rang = reste.slice(4, 9);
    return [s.slice(0, i), annee, rang].filter(Boolean).join('-');
  }
  return s;
}

// formaterNumero : un numéro complet se lit depuis la fin (5 chiffres du
// rang, 4 de l'année), ce qui règle les marques qui contiennent
// elles-mêmes « 20 » (CT20-2026-00001) ; sinon, règle de saisie ci-dessus.
export function formaterNumero(texte) {
  const s = garder(texte);
  const m = /^([A-Z][A-Z0-9]{1,4})(20\d\d)(\d{5})$/.exec(s);
  return m ? `${m[1]}-${m[2]}-${m[3]}` : numeroEnCours(texte);
}

// Action Svelte : use:tirets={formaterCode}. Comme majuscules.js, elle
// passe avant bind:value (phase de capture) et garde le curseur après
// le même nombre de lettres et chiffres.
export function tirets(champ, formater) {
  const surSaisie = () => {
    const ancien = champ.value;
    const nouveau = formater(ancien);
    if (nouveau === ancien) return;
    const curseur = champ.selectionStart ?? ancien.length;
    const avant = garder(ancien.slice(0, curseur)).length;
    champ.value = nouveau;
    let pos = 0;
    for (let vus = 0; pos < nouveau.length && vus < avant; pos++) {
      if (/[A-Z0-9]/.test(nouveau[pos])) vus++;
    }
    // Juste après un tiret ajouté, le curseur passe derrière lui.
    if (pos === curseur && nouveau[pos] === '-' && pos === nouveau.length - 1) pos++;
    if (document.activeElement === champ) champ.setSelectionRange(pos, pos);
  };
  champ.addEventListener('input', surSaisie, { capture: true });
  return {
    update(f) { formater = f; },
    destroy: () => champ.removeEventListener('input', surSaisie, { capture: true }),
  };
}
