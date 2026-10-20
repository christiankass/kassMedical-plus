<script>
  import { dateHeure } from './api.js';

  // Courbe d'une constante dans le temps. La bande verte pâle montre la
  // norme ; un point hors norme est rouge. Plusieurs séries possibles
  // (tension : systolique et diastolique).
  let {
    titre,
    unite,
    mesures, // [{ priseLe, … }]
    series, // [{ cle, libelle }]
    norme = null, // { bas, haut } ou null
    anomalies = true, // colorer les points hors norme
  } = $props();

  const L = 560;
  const H = 170;
  const marge = { g: 44, d: 12, h: 12, b: 26 };

  let points = $derived(
    series.map((s) => ({
      ...s,
      valeurs: mesures
        .map((m, i) => ({ i, m, v: m[s.cle], anomalie: anomalies ? m.anomalies?.[s.cle] : undefined }))
        .filter((p) => p.v != null),
    })),
  );
  let toutes = $derived(points.flatMap((s) => s.valeurs.map((p) => p.v)));
  let bornes = $derived.by(() => {
    if (!toutes.length) return [0, 1];
    let min = Math.min(...toutes, norme?.bas ?? Infinity);
    let max = Math.max(...toutes, norme?.haut ?? -Infinity);
    if (min === max) [min, max] = [min - 1, max + 1];
    const pas = (max - min) * 0.12;
    return [min - pas, max + pas];
  });
  const x = (i) =>
    mesures.length < 2 ? (marge.g + L - marge.d) / 2 : marge.g + (i * (L - marge.g - marge.d)) / (mesures.length - 1);
  const y = (v) => H - marge.b - ((v - bornes[0]) * (H - marge.h - marge.b)) / (bornes[1] - bornes[0]);
  const fmt = (v) => String(Math.round(v * 10) / 10).replace('.', ',');
  let derniere = $derived(points.map((s) => s.valeurs.at(-1)?.v).filter((v) => v != null));
</script>

{#if toutes.length}
  <figure class="courbe carte">
    <figcaption>
      <span class="etiquette">{titre}</span>
      <span class="mono">{derniere.map(fmt).join(' / ')} <span class="petit">{unite}</span></span>
    </figcaption>
    <svg viewBox="0 0 {L} {H}" role="img" aria-label="Évolution : {titre}">
      {#if norme}
        {@const haut = y(Math.min(norme.haut ?? bornes[1], bornes[1]))}
        {@const bas = y(Math.max(norme.bas ?? bornes[0], bornes[0]))}
        <rect class="norme" x={marge.g} y={haut} width={L - marge.g - marge.d} height={Math.max(0, bas - haut)} />
      {/if}
      {#each [bornes[0] + (bornes[1] - bornes[0]) * 0.12, (bornes[0] + bornes[1]) / 2, bornes[1] - (bornes[1] - bornes[0]) * 0.12] as g (g)}
        <line class="grille" x1={marge.g} x2={L - marge.d} y1={y(g)} y2={y(g)} />
        <text class="axe" x={marge.g - 6} y={y(g) + 4} text-anchor="end">{fmt(g)}</text>
      {/each}
      {#each points as s, n (s.cle)}
        {#if s.valeurs.length > 1}
          <polyline class="ligne serie-{n}" points={s.valeurs.map((p) => `${x(p.i)},${y(p.v)}`).join(' ')} />
        {/if}
        {#each s.valeurs as p (p.i)}
          <circle class="point serie-{n}" class:anomalie={p.anomalie} cx={x(p.i)} cy={y(p.v)} r={p.anomalie ? 5 : 3.5}>
            <title>{s.libelle} : {fmt(p.v)} {unite} — {dateHeure(p.m.priseLe)}</title>
          </circle>
        {/each}
      {/each}
      {#if mesures.length > 1}
        <text class="axe" x={marge.g} y={H - 6}>{dateHeure(mesures[0].priseLe)}</text>
        <text class="axe" x={L - marge.d} y={H - 6} text-anchor="end">{dateHeure(mesures.at(-1).priseLe)}</text>
      {/if}
    </svg>
    {#if series.length > 1}
      <p class="legende petit">
        {#each series as s, n (s.cle)}<span class="serie-{n}">● {s.libelle}</span>{/each}
      </p>
    {/if}
  </figure>
{/if}
