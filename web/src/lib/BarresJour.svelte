<script>
  // Barres verticales d'une valeur par jour du mois (une seule série).
  // Le survol d'une barre montre le jour et la valeur ; un tableau caché
  // donne les mêmes chiffres aux lecteurs d'écran.
  let { points = [], titre, formater = (v) => String(v), axe = null, joursDuMois = 31 } = $props();
  let formaterAxe = $derived(axe ?? formater);

  const L = 640, H = 200, gauche = 58, bas = 26, haut = 12;
  let survol = $state(null);

  let max = $derived(Math.max(1, ...points.map((p) => p.valeur)));
  // Graduation ronde : 1, 2 ou 5 × 10^n.
  let pas = $derived.by(() => {
    const brut = max / 3;
    const p = 10 ** Math.floor(Math.log10(brut || 1));
    // Jamais moins de 1 : on compte des consultations et des francs entiers.
    return Math.max(1, [1, 2, 5, 10].map((k) => k * p).find((v) => v >= brut) ?? p);
  });
  let plafond = $derived(Math.max(pas, Math.ceil(max / pas) * pas));
  let lignes = $derived(Array.from({ length: Math.round(plafond / pas) + 1 }, (_, i) => i * pas));
  let largeur = $derived((L - gauche) / joursDuMois);
  const y = (v) => H - bas - ((H - bas - haut) * v) / plafond;
  const jourCourt = (j) => String(Number(j.slice(8)));
  const jourLong = (j) =>
    new Date(j + 'T12:00:00').toLocaleDateString('fr-FR', { weekday: 'long', day: 'numeric', month: 'long' });
</script>

<figure class="barres-jour">
  <figcaption class="visuellement-cache">{titre}</figcaption>
  <div class="zone">
    <svg viewBox="0 0 {L} {H}" role="img" aria-label={titre} onmouseleave={() => (survol = null)}>
      {#each lignes as v (v)}
        <line class="grille" x1={gauche} x2={L} y1={y(v)} y2={y(v)} />
        <text class="axe" x={gauche - 6} y={y(v) + 4} text-anchor="end">{formaterAxe(v)}</text>
      {/each}
      {#each points as p, i (p.jour)}
        {@const x = gauche + i * largeur}
        {@const h = H - bas - y(p.valeur)}
        <!-- Zone de survol plus large que la barre. -->
        <rect
          class="cible"
          x={x}
          y={haut}
          width={largeur}
          height={H - bas - haut}
          role="presentation"
          onmouseenter={() => (survol = { i, p })}
        />
        {#if p.valeur > 0}
          <path
            class="barre"
            class:active={survol?.i === i}
            d="M{x + 1.5},{H - bas} v{-(h - Math.min(4, h))} q0,-{Math.min(4, h)} {Math.min(4, h)},-{Math.min(4, h)} h{largeur - 3 - 2 * Math.min(4, h)} q{Math.min(4, h)},0 {Math.min(4, h)},{Math.min(4, h)} v{h - Math.min(4, h)} z"
          />
        {/if}
        {#if i === 0 || (i + 1) % 5 === 0}
          <text class="axe" x={x + largeur / 2} y={H - 5} text-anchor="middle">{jourCourt(p.jour)}</text>
        {/if}
      {/each}
      <line class="base" x1={gauche} x2={L} y1={H - bas} y2={H - bas} />
    </svg>
    {#if survol}
      <div class="bulle" style="left:{Math.min(85, Math.max(15, ((gauche + (survol.i + 0.5) * largeur) / L) * 100))}%">
        <span>{jourLong(survol.p.jour)}</span>
        <strong>{formater(survol.p.valeur)}</strong>
      </div>
    {/if}
  </div>
  <!-- Le tableau est dans une boîte cachée : un tableau ignore la hauteur
       qu'on lui donne et allongerait la page. -->
  <div class="visuellement-cache">
    <table>
      <thead><tr><th>Jour</th><th>{titre}</th></tr></thead>
      <tbody>
        {#each points as p (p.jour)}<tr><td>{p.jour}</td><td>{formater(p.valeur)}</td></tr>{/each}
      </tbody>
    </table>
  </div>
</figure>
