<script>
  import qrcode from 'qrcode-generator';

  // Code QR d'une adresse, dessiné en SVG : le patient le photographie
  // avec son téléphone au lieu de taper l'adresse.
  let { texte, taille = 140, titre = '' } = $props();

  let dessin = $derived.by(() => {
    const qr = qrcode(0, 'M');
    qr.addData(texte);
    qr.make();
    const n = qr.getModuleCount();
    let d = '';
    for (let l = 0; l < n; l++) for (let c = 0; c < n; c++) if (qr.isDark(l, c)) d += `M${c} ${l}h1v1h-1z`;
    return { n, d };
  });
</script>

<svg
  class="code-qr"
  width={taille}
  height={taille}
  viewBox="-2 -2 {dessin.n + 4} {dessin.n + 4}"
  role="img"
  aria-label={titre || `Code QR de ${texte}`}
  shape-rendering="crispEdges"
>
  <rect x="-2" y="-2" width={dessin.n + 4} height={dessin.n + 4} fill="#fff" />
  <path d={dessin.d} fill="#13294b" />
</svg>
