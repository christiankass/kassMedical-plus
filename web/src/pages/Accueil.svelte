<script>
  import { onMount } from 'svelte';
  import { api, montant } from '../lib/api.js';
  import Icone from '../lib/Icone.svelte';
  import { alerteAbonnement } from '../lib/abonnement.js';
  import Carte from '../lib/ui/Carte.svelte';
  import TitreCarte from '../lib/ui/TitreCarte.svelte';
  import PastilleIcone from '../lib/ui/PastilleIcone.svelte';

  let { moi } = $props();

  // Tableau de bord clair (essai du 28/10/2026, d'après le modèle choisi
  // par christian) : cartes claires, une seule couleur d'accent, un petit
  // graphique de la semaine dans chaque carte de chiffre.
  const aModule = (id) => moi.modules.some((m) => m.id === id);
  const prenom = moi.utilisateur.nomComplet;
  const aujourdhui = new Date().toLocaleDateString('fr-FR', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });
  const jourISO = new Date().toLocaleDateString('sv-SE'); // AAAA-MM-JJ, heure locale

  let chiffres = $state(null); // directeur
  let rendezVous = $state(null); // accueil, infirmier, médecin
  let passages = $state(null);
  let alerteAb = $state(''); // directeur, sur le serveur de la clinique

  onMount(() => {
    if (aModule('application'))
      api.abonnement.lire().then((a) => (alerteAb = alerteAbonnement(a.abonnement, a.joursAvantFin))).catch(() => {});
    if (aModule('statistiques')) api.statistiques().then((t) => (chiffres = t)).catch(() => {});
    if (aModule('rendez-vous')) {
      api.accueil.agenda(jourISO).then((a) => (rendezVous = a.rendezVous)).catch(() => {});
      api.accueil.file().then((f) => (passages = f.passages)).catch(() => {});
    }
  });

  // Les 7 derniers jours (jusqu'à aujourd'hui) d'une série du mois.
  const semaine = (points = []) => points.filter((p) => p.jour <= jourISO).slice(-7);
  const jourCourt = (j) => new Date(j + 'T12:00:00').toLocaleDateString('fr-FR', { weekday: 'short' }).replace('.', '');

  // Courbe lissée d'une semaine, dans une boîte de 260 × 70.
  function courbe(points) {
    if (points.length < 2) return null;
    const max = Math.max(1, ...points.map((p) => p.valeur));
    const xy = points.map((p, i) => [(i * 260) / (points.length - 1), 62 - (p.valeur / max) * 54]);
    let d = `M${xy[0][0]},${xy[0][1]}`;
    for (let i = 1; i < xy.length; i++) {
      const [x0, y0] = xy[i - 1];
      const [x1, y1] = xy[i];
      const mx = (x0 + x1) / 2;
      d += ` C${mx},${y0} ${mx},${y1} ${x1},${y1}`;
    }
    return { d, aire: `${d} L260,70 L0,70 Z`, dernier: xy[xy.length - 1] };
  }

  let consultations = $derived(chiffres ? semaine(chiffres.consultations.parJour) : []);
  let recettes = $derived(chiffres ? semaine(chiffres.recettes.parJour) : []);
  let maxRecettes = $derived(Math.max(1, ...recettes.map((p) => p.valeur)));
  let traceConsultations = $derived(courbe(consultations));
  let tauxLits = $derived(chiffres && chiffres.lits.actifs ? Math.round((chiffres.lits.occupes * 100) / chiffres.lits.actifs) : 0);

  // Rendez-vous du jour, dans l'ordre de l'heure.
  let rdvJour = $derived((rendezVous ?? []).filter((r) => r.statut !== 'annule').sort((a, b) => a.debut.localeCompare(b.debut)));
  let enAttente = $derived((passages ?? []).filter((p) => p.statut === 'attente').length);
  let enConsultation = $derived((passages ?? []).filter((p) => p.statut === 'consultation').length);
  const libellesRdv = { prevu: 'Prévu', arrive: 'Arrivé', absent: 'Absent', annule: 'Annulé' };
  const heure = (d) => d.slice(11, 16);
</script>

<header class="flex flex-wrap items-end justify-between gap-4">
  <div class="pile gap-[0.15rem]">
    <p class="m-0 text-[0.9rem] text-encre-2 first-letter:uppercase">{aujourdhui}</p>
    <h1 class="text-[2rem] font-normal text-encre">Bonjour, {prenom} !</h1>
    <p class="m-0 text-encre-2">{moi.libelleRole} · {moi.clinique.nom}</p>
  </div>
  {#if aModule('statistiques')}
    <a class="bouton secondaire" href="#/module/statistiques"><Icone nom="statistiques" taille={18} /> Toutes les statistiques</a>
  {/if}
</header>

{#if alerteAb}
  <p class="mx-0 mt-0 mb-4 flex items-center gap-[0.6rem] rounded-[12px] border border-attention/30 bg-attention-pale px-4 py-3 text-attention" role="status">
    <Icone nom="alerte" taille={20} />
    <span>{alerteAb} <a href="#/module/application">Payer l'abonnement par Mobile Money</a></span>
  </p>
{/if}

{#if chiffres}
  <section class="grid grid-cols-[repeat(auto-fit,minmax(min(250px,100%),1fr))] gap-4" aria-label="Aujourd'hui dans la clinique">
    <Carte href="#/module/statistiques">
      <TitreCarte icone="consultations">Consultations du jour</TitreCarte>
      <p class="mt-[0.35rem] mb-0 font-titre text-[2.4rem] leading-[1.1] font-normal text-encre">{chiffres.aujourdhui.consultations}</p>
      <p class="m-0 text-[0.88rem] text-encre-2">{chiffres.consultations.total} ce mois-ci</p>
      {#if traceConsultations}
        <svg class="mt-[0.4rem] h-auto w-full overflow-visible" viewBox="0 0 260 86" role="img" aria-label="Consultations des 7 derniers jours">
          <path d={traceConsultations.aire} class="fill-bleu-pale" />
          <path d={traceConsultations.d} class="fill-none stroke-accent stroke-[2.5]" />
          <circle cx={traceConsultations.dernier[0]} cy={traceConsultations.dernier[1]} r="4.5" class="fill-surface stroke-bleu-fort stroke-[2.5]" />
          {#each consultations as p, i (p.jour)}
            <text class="fill-encre-2 text-[10px]" x={(i * 260) / (consultations.length - 1)} y="84" text-anchor={i === 0 ? 'start' : i === consultations.length - 1 ? 'end' : 'middle'}>{jourCourt(p.jour)}</text>
          {/each}
        </svg>
      {/if}
    </Carte>

    <Carte href="#/module/statistiques">
      <TitreCarte icone="caisse">Encaissé aujourd'hui</TitreCarte>
      <p class="mt-[0.35rem] mb-0 font-titre text-[1.9rem] leading-[1.1] font-normal text-encre">{montant(chiffres.aujourdhui.encaisse, chiffres.monnaie)}</p>
      <p class="m-0 text-[0.88rem] text-encre-2">{montant(chiffres.recettes.encaisse, chiffres.monnaie)} ce mois-ci</p>
      {#if recettes.length}
        <div class="mt-[0.4rem] grid h-[86px] auto-cols-fr grid-flow-col gap-[0.4rem]" role="img" aria-label="Encaissements des 7 derniers jours">
          {#each recettes as p (p.jour)}
            <div class="grid min-h-0 grid-rows-[1fr_auto] justify-items-center gap-[0.2rem]">
              <span class="w-full max-w-[1.6rem] self-end rounded-sm {p.jour === jourISO ? 'bg-accent' : 'bg-trait'}" style="height:{Math.max(4, (p.valeur / maxRecettes) * 100)}%"></span>
              <small class="text-[10px] text-encre-2">{jourCourt(p.jour)}</small>
            </div>
          {/each}
        </div>
      {/if}
    </Carte>

    <Carte href="#/module/statistiques">
      <TitreCarte icone="hospitalisation">Lits occupés</TitreCarte>
      <p class="mt-[0.35rem] mb-0 font-titre text-[2.4rem] leading-[1.1] font-normal text-encre">{chiffres.lits.occupes} <small class="text-[1.2rem] text-encre-2">/ {chiffres.lits.actifs}</small></p>
      <p class="m-0 text-[0.88rem] text-encre-2">{tauxLits} % d'occupation · {chiffres.lits.admissions} admissions ce mois-ci</p>
      <div class="mt-2 mb-[0.2rem] h-[0.8rem] overflow-hidden rounded-full bg-bleu-pale" role="img" aria-label="{tauxLits} % des lits occupés"><span class="block h-full rounded-full bg-accent" style="width:{tauxLits}%"></span></div>
      <p class="m-0 text-[0.88rem] text-encre-2">{chiffres.aujourdhui.patients} patients reçus aujourd'hui</p>
    </Carte>

    <Carte href="#/module/statistiques">
      <TitreCarte icone="pharmacie">Médicaments à commander</TitreCarte>
      <p class="mt-[0.35rem] mb-0 font-titre text-[2.4rem] leading-[1.1] font-normal {chiffres.stock.ruptures.length > 0 ? 'text-critique' : 'text-encre'}">{chiffres.stock.ruptures.length}</p>
      {#if chiffres.stock.ruptures.length}
        <ul class="mt-[0.2rem] mb-0 pl-[1.1rem] text-[0.92rem]">
          {#each chiffres.stock.ruptures.slice(0, 3) as r (r.produitId)}<li>{r.produit}</li>{/each}
          {#if chiffres.stock.ruptures.length > 3}<li class="m-0 text-[0.88rem] text-encre-2">et {chiffres.stock.ruptures.length - 3} {chiffres.stock.ruptures.length - 3 > 1 ? "autres" : "autre"}</li>{/if}
        </ul>
      {:else}
        <p class="m-0 text-[0.88rem] text-encre-2">Le stock est suffisant.</p>
      {/if}
    </Carte>
  </section>
{/if}

{#if rendezVous}
  <section class="grid grid-cols-[repeat(auto-fit,minmax(min(250px,100%),1fr))] gap-4" aria-label="La journée">
    <Carte>
      <TitreCarte icone="rendez-vous">Rendez-vous du jour</TitreCarte>
      <p class="mt-[0.35rem] mb-0 font-titre text-[2.4rem] leading-[1.1] font-normal text-encre">{rdvJour.length}</p>
      <p class="m-0 text-[0.88rem] text-encre-2">{rdvJour.filter((r) => r.statut === 'arrive').length} déjà arrivés</p>
    </Carte>
    <Carte>
      <TitreCarte icone="patients">Salle d'attente</TitreCarte>
      <p class="mt-[0.35rem] mb-0 font-titre text-[2.4rem] leading-[1.1] font-normal text-encre">{enAttente}</p>
      <p class="m-0 text-[0.88rem] text-encre-2">{enConsultation} en consultation en ce moment</p>
    </Carte>
  </section>

  <Carte element="section" large aria-labelledby="titre-rdv">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <TitreCarte icone="rendez-vous" id="titre-rdv">Rendez-vous d'aujourd'hui</TitreCarte>
      <a href="#/module/rendez-vous">Voir l'agenda</a>
    </div>
    {#if rdvJour.length}
      <div class="tableau">
        <table>
          <thead><tr><th>Heure</th><th>Patient</th><th>Médecin</th><th>Motif</th><th>Statut</th></tr></thead>
          <tbody>
            {#each rdvJour.slice(0, 8) as r (r.id)}
              <tr>
                <td class="mono">{heure(r.debut)}</td>
                <td><strong>{r.patient.nomComplet}</strong><br /><span class="petit mono">{r.patient.numero}</span></td>
                <td>{r.medecin || '—'}{#if r.service}<br /><span class="petit">{r.service}</span>{/if}</td>
                <td>{r.motif || '—'}</td>
                <td><span class="puce rdv-{r.statut}">{libellesRdv[r.statut]}</span></td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if rdvJour.length > 8}<p class="m-0 text-[0.88rem] text-encre-2">et {rdvJour.length - 8} {rdvJour.length - 8 > 1 ? "autres" : "autre"} dans l'agenda.</p>{/if}
    {:else}
      <p class="m-0 text-[0.88rem] text-encre-2">Aucun rendez-vous aujourd'hui.</p>
    {/if}
  </Carte>
{/if}

<section class="pile gap-3" aria-labelledby="titre-acces">
  <h2 id="titre-acces" class="text-[1.15rem] font-medium">Accès rapide</h2>
  <div class="grid grid-cols-[repeat(auto-fill,minmax(min(260px,100%),1fr))] gap-3">
    {#each moi.modules as m (m.id)}
      <a class="flex items-start gap-[0.8rem] rounded-[14px] border border-trait bg-surface px-4 py-[0.9rem] text-encre no-underline hover:border-accent" href="#/module/{m.id}">
        <PastilleIcone nom={m.id} icone={22} />
        <span class="pile gap-[0.1rem]">
          <strong class="font-medium">{m.titre}</strong>
          <span class="petit">{m.description}</span>
        </span>
      </a>
    {:else}
      <p>Aucun module n'est disponible pour votre rôle.</p>
    {/each}
  </div>
</section>
