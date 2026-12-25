<script>
  import { onMount } from 'svelte';
  import Icone from '../lib/Icone.svelte';
  import { initiales } from '../lib/api.js';

  // Page de l'appel de téléconsultation, sur le serveur en ligne. On y
  // entre avec une invitation signée (le jeton de l'adresse), sans compte.
  //
  // L'image et le son vont d'un appareil à l'autre (WebRTC), directement
  // ou par le relais du serveur en ligne. Le serveur ne transmet que les
  // messages de mise en relation ; rien n'est enregistré.
  //
  // Le médecin propose l'appel (« offre ») ; le patient répond. Si l'un
  // des deux recharge sa page, le médecin repropose l'appel.
  let { jeton } = $props();

  let infos = $state(null);
  let erreur = $state('');
  let etat = $state('preparation'); // preparation, attente, connexion, en-cours, coupe, termine, quitte
  let autreConnecte = $state(false);
  let voixSeule = $state(false); // pas d'image envoyée ni reçue
  let voixAuto = $state(false); // passé en voix seule à cause de la connexion
  let microCoupe = $state(false);
  let sansCamera = $state(false); // pas de caméra sur cet appareil (ou refusée)
  let avis = $state(''); // message passager en bas de l'écran
  let debutAppel = $state(0);
  let maintenant = $state(Date.now());
  let qualite = $state(''); // bonne, moyenne, faible

  let videoDistante = $state();
  let videoLocale = $state();
  let fluxLocal = null;
  let pc = null;
  let offreEnCours = ''; // identifiant de la dernière offre du médecin
  let dernier = -1;
  let arrete = false;
  let mauvaisesMesures = 0;
  let mesuresPrecedentes = null;

  const base = `/api/appel/${encodeURIComponent(jeton)}`;
  const estMedecin = () => infos?.role === 'medecin';

  async function requete(methode, chemin, corps) {
    const r = await fetch(base + chemin, {
      method: methode,
      headers: corps ? { 'Content-Type': 'application/json' } : {},
      body: corps ? JSON.stringify(corps) : undefined,
    });
    const d = await r.json().catch(() => ({}));
    if (!r.ok) {
      const e = new Error(d.erreur || "L'appel ne répond pas.");
      e.statut = r.status;
      throw e;
    }
    return d;
  }

  const poster = (type, donnees) => requete('POST', '/messages', { type, donnees });

  onMount(() => {
    demarrer();
    const minuteur = setInterval(() => (maintenant = Date.now()), 1000);
    const mesure = setInterval(mesurer, 3000);
    const quitter = () => {
      if (arrete) return;
      navigator.sendBeacon?.(base + '/messages', JSON.stringify({ type: 'quitte' }));
    };
    window.addEventListener('pagehide', quitter);
    return () => {
      arrete = true;
      clearInterval(minuteur);
      clearInterval(mesure);
      window.removeEventListener('pagehide', quitter);
      fermerConnexion();
      fluxLocal?.getTracks().forEach((t) => t.stop());
    };
  });

  async function demarrer() {
    try {
      infos = await requete('GET', '');
    } catch (e) {
      erreur = e.message;
      etat = 'erreur';
      return;
    }
    document.title = `Appel · ${infos.autre || 'téléconsultation'}`;
    if (!navigator.mediaDevices?.getUserMedia || !window.RTCPeerConnection) {
      erreur = "Ce navigateur ne peut pas faire d'appel vidéo. Ouvrez ce lien avec Chrome, Edge ou Firefox (à jour).";
      etat = 'erreur';
      return;
    }
    await ouvrirCameraEtMicro();
    if (!fluxLocal) return;
    try {
      const e = await requete('GET', '/messages?apres=-1');
      dernier = e.dernier;
      autreConnecte = e.autreConnecte;
      await poster('present');
    } catch (e) {
      erreur = e.message;
      etat = 'erreur';
      return;
    }
    etat = 'attente';
    if (estMedecin()) await proposer();
    ecouter();
  }

  // Caméra et micro. Image petite et fluide : elle passe mieux en 3G.
  async function ouvrirCameraEtMicro() {
    const audio = { echoCancellation: true, noiseSuppression: true, autoGainControl: true };
    try {
      fluxLocal = await navigator.mediaDevices.getUserMedia({
        audio,
        video: { width: { ideal: 640 }, height: { ideal: 360 }, frameRate: { ideal: 15, max: 20 }, facingMode: 'user' },
      });
    } catch {
      // Pas de caméra, ou caméra refusée : l'appel se fait en voix seule.
      try {
        fluxLocal = await navigator.mediaDevices.getUserMedia({ audio });
        sansCamera = true;
      } catch {
        erreur =
          "Le micro n'est pas accessible. Autorisez le micro (et la caméra) pour ce site dans le navigateur, puis rechargez la page.";
        etat = 'erreur';
        return;
      }
    }
    if (videoLocale) videoLocale.srcObject = fluxLocal;
  }

  // ---------- Messages de mise en relation ----------

  async function ecouter() {
    let echecs = 0;
    while (!arrete) {
      try {
        const e = await requete('GET', `/messages?apres=${dernier}`);
        echecs = 0;
        autreConnecte = e.autreConnecte;
        for (const m of e.messages) {
          dernier = Math.max(dernier, m.n);
          await recevoir(m);
        }
        if (e.messages.length === 0) dernier = Math.max(dernier, e.dernier);
        if (e.termine && !estMedecin() && etat !== 'termine') terminer('Le médecin a terminé l\'appel.');
      } catch (e) {
        if (e.statut === 403) {
          erreur = e.message;
          etat = 'erreur';
          return;
        }
        echecs++;
        avis = 'Connexion à internet perdue, nouvel essai…';
        await new Promise((r) => setTimeout(r, Math.min(2000 * echecs, 10000)));
      }
    }
  }

  async function recevoir(m) {
    const d = m.donnees ?? {};
    switch (m.type) {
      case 'present':
        // Le patient vient d'ouvrir (ou de recharger) sa page : le médecin
        // lui repropose l'appel.
        if (estMedecin()) {
          avis = `${infos.autre} a rejoint l'appel.`;
          await proposer();
        }
        break;
      case 'offre':
        if (!estMedecin()) {
          if (etat === 'termine') etat = 'attente';
          await repondre(d);
        }
        break;
      case 'reponse':
        if (estMedecin() && d.id === offreEnCours && pc && pc.signalingState === 'have-local-offer') {
          await pc.setRemoteDescription({ type: 'answer', sdp: d.sdp });
        }
        break;
      case 'voix':
        appliquerVoixSeule(!!d.seule, false);
        if (d.seule) avis = d.auto ? 'Connexion faible : l\'appel continue en voix seule.' : `${infos.autre} a coupé la vidéo.`;
        else avis = 'La vidéo est revenue.';
        break;
      case 'fin':
        if (!estMedecin()) terminer('Le médecin a terminé l\'appel.');
        break;
      case 'quitte':
        avis = `${infos.autre} a quitté l'appel.`;
        if (estMedecin() && etat === 'en-cours') etat = 'attente';
        break;
    }
  }

  // ---------- Connexion WebRTC ----------

  function nouvelleConnexion() {
    fermerConnexion();
    const c = new RTCPeerConnection({ iceServers: infos.ice ?? [] });
    fluxLocal.getTracks().forEach((t) => c.addTrack(t, fluxLocal));
    c.ontrack = (ev) => {
      if (videoDistante && ev.streams[0] && videoDistante.srcObject !== ev.streams[0]) videoDistante.srcObject = ev.streams[0];
    };
    c.onconnectionstatechange = () => {
      if (c !== pc) return;
      switch (c.connectionState) {
        case 'connected':
          if (etat !== 'en-cours') {
            etat = 'en-cours';
            if (!debutAppel) debutAppel = Date.now();
            avis = '';
          }
          limiterDebit(c);
          if (voixSeule) appliquerVoixSeule(true, false);
          break;
        case 'disconnected':
          etat = 'coupe';
          break;
        case 'failed':
          etat = 'coupe';
          // Le médecin relance l'appel ; le patient attend sa nouvelle offre.
          if (estMedecin()) setTimeout(() => !arrete && c === pc && proposer(), 1500);
          break;
      }
    };
    pc = c;
    mesuresPrecedentes = null;
    return c;
  }

  function fermerConnexion() {
    if (pc) {
      pc.onconnectionstatechange = null;
      pc.close();
      pc = null;
    }
  }

  // Attend que l'appareil ait trouvé ses adresses (au plus 4 secondes),
  // pour tout envoyer en un seul message.
  function adressesTrouvees(c) {
    if (c.iceGatheringState === 'complete') return Promise.resolve();
    return new Promise((ok) => {
      const fin = () => {
        c.removeEventListener('icegatheringstatechange', verifier);
        ok();
      };
      const verifier = () => c.iceGatheringState === 'complete' && fin();
      c.addEventListener('icegatheringstatechange', verifier);
      setTimeout(fin, 4000);
    });
  }

  async function proposer() {
    const c = nouvelleConnexion();
    const id = Math.random().toString(36).slice(2);
    offreEnCours = id;
    if (etat !== 'en-cours') etat = autreConnecte ? 'connexion' : 'attente';
    await c.setLocalDescription(await c.createOffer());
    await adressesTrouvees(c);
    if (c !== pc) return;
    await poster('offre', { id, sdp: c.localDescription.sdp, voixSeule });
  }

  async function repondre(d) {
    const c = nouvelleConnexion();
    etat = 'connexion';
    if (d.voixSeule) appliquerVoixSeule(true, false);
    await c.setRemoteDescription({ type: 'offer', sdp: d.sdp });
    await c.setLocalDescription(await c.createAnswer());
    await adressesTrouvees(c);
    if (c !== pc) return;
    await poster('reponse', { id: d.id, sdp: c.localDescription.sdp });
  }

  // Image limitée à 250 kbit/s : assez pour voir le patient, et ça passe
  // en 3G. La voix garde la priorité.
  function limiterDebit(c) {
    for (const s of c.getSenders()) {
      if (s.track?.kind !== 'video') continue;
      const p = s.getParameters();
      if (!p.encodings?.length) p.encodings = [{}];
      p.encodings[0].maxBitrate = 250000;
      p.degradationPreference = 'maintain-framerate';
      s.setParameters(p).catch(() => {});
    }
  }

  // ---------- Voix seule ----------

  // Voix seule : on n'envoie plus d'image (la bande passante va à la voix).
  function appliquerVoixSeule(oui, prevenir, auto = false) {
    voixSeule = oui;
    if (!oui) voixAuto = false;
    const video = fluxLocal?.getVideoTracks()[0] ?? null;
    if (pc) {
      for (const s of pc.getSenders()) {
        if (s.track?.kind === 'video' || (s.track === null && video && !oui)) {
          s.replaceTrack(oui ? null : video).catch(() => {});
        }
      }
    }
    if (prevenir) poster('voix', { seule: oui, auto }).catch(() => {});
  }

  function basculerVoix() {
    appliquerVoixSeule(!voixSeule, true);
    mauvaisesMesures = 0;
  }

  function basculerMicro() {
    microCoupe = !microCoupe;
    fluxLocal?.getAudioTracks().forEach((t) => (t.enabled = !microCoupe));
  }

  // Toutes les 3 secondes : si la connexion est trop faible trois fois de
  // suite (moins de 150 kbit/s possibles, ou plus de 15 % de paquets
  // perdus), l'appel passe tout seul en voix seule.
  async function mesurer() {
    if (!pc || etat !== 'en-cours') return;
    let debit = null;
    let perdus = 0;
    let recus = 0;
    try {
      const stats = await pc.getStats();
      stats.forEach((r) => {
        if (r.type === 'candidate-pair' && r.state === 'succeeded' && r.nominated && r.availableOutgoingBitrate)
          debit = r.availableOutgoingBitrate;
        if (r.type === 'inbound-rtp' && (r.kind === 'video' || r.kind === 'audio')) {
          perdus += r.packetsLost ?? 0;
          recus += r.packetsReceived ?? 0;
        }
      });
    } catch {
      return;
    }
    let perte = 0;
    if (mesuresPrecedentes) {
      const dp = perdus - mesuresPrecedentes.perdus;
      const dr = recus - mesuresPrecedentes.recus;
      if (dp + dr > 0) perte = dp / (dp + dr);
    }
    mesuresPrecedentes = { perdus, recus };
    const faible = (debit !== null && debit < 150000) || perte > 0.15;
    qualite = faible ? 'faible' : (debit !== null && debit < 400000) || perte > 0.05 ? 'moyenne' : 'bonne';
    if (voixSeule) return;
    mauvaisesMesures = faible ? mauvaisesMesures + 1 : 0;
    if (mauvaisesMesures >= 3) {
      mauvaisesMesures = 0;
      voixAuto = true;
      appliquerVoixSeule(true, true, true);
      avis = "Connexion faible : l'appel continue en voix seule.";
    }
  }

  // ---------- Fin ----------

  async function raccrocher() {
    if (estMedecin()) {
      await poster('fin').catch(() => {});
      terminer("Appel terminé. Vous pouvez finir la consultation dans kassMedical+ et fermer cette fenêtre.");
    } else {
      await poster('quitte').catch(() => {});
      fermerConnexion();
      etat = 'quitte';
    }
  }

  function terminer(texte) {
    fermerConnexion();
    etat = 'termine';
    avis = texte;
    debutAppel = 0;
  }

  async function revenir() {
    etat = 'attente';
    avis = '';
    await poster('present').catch(() => {});
    if (estMedecin()) await proposer();
  }

  function duree(ms) {
    const s = Math.max(0, Math.floor(ms / 1000));
    return `${String(Math.floor(s / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`;
  }

  $effect(() => {
    // La vidéo locale apparaît dès que l'élément existe.
    if (videoLocale && fluxLocal && videoLocale.srcObject !== fluxLocal) videoLocale.srcObject = fluxLocal;
  });

  $effect(() => {
    if (!avis) return;
    const t = setTimeout(() => (avis = ''), 8000);
    return () => clearTimeout(t);
  });

  const textesEtat = {
    preparation: 'Préparation de la caméra et du micro…',
    attente: '',
    connexion: 'Connexion…',
    coupe: 'Connexion coupée, reconnexion…',
  };
  // Classes Tailwind partagées par les blocs de l'écran d'appel.
  const centre =
    'absolute inset-0 z-[1] grid place-content-center justify-items-center gap-3 p-6 text-center ' +
    '[&_h1]:text-[1.5rem] [&_h1]:font-medium [&_h1]:text-blanc max-[620px]:[&_h1]:text-[1.25rem] [&_p]:max-w-[32rem] [&_p]:text-sur-nuit';
  const rond =
    'grid min-w-[72px] cursor-pointer justify-items-center gap-[0.3rem] border-0 bg-transparent p-0 text-[0.8rem] text-blanc shadow-none font-[inherit] leading-[inherit] [font-weight:inherit] ' +
    '[&_.icone]:grid [&_.icone]:size-[60px] [&_.icone]:place-items-center [&_.icone]:rounded-full ' +
    'focus-visible:[&_.icone]:outline-3 focus-visible:[&_.icone]:outline-offset-2 focus-visible:[&_.icone]:outline-turquoise-clair';
  const rondNormal = '[&_.icone]:bg-blanc/16 hover:[&_.icone]:bg-blanc/26';
  const rondCoupe = '[&_.icone]:bg-blanc [&_.icone]:text-nuit';
  const boutonRappel = 'mt-2 grid cursor-pointer gap-[0.4rem] rounded-full border-0 bg-accent px-[1.4rem] py-[0.7rem] text-blanc [font:inherit]';
  // Barres de qualité de la connexion : 3 vertes, 2 jaunes ou 1 rouge.
  function barreSignal(n) {
    const allumee =
      (qualite === 'bonne' && 'bg-signal-bon') ||
      (qualite === 'moyenne' && n <= 2 && 'bg-signal-moyen') ||
      (qualite === 'faible' && n === 1 && 'bg-signal-faible');
    return `w-1 rounded-[1px] ${allumee || 'bg-blanc/30'}`;
  }
</script>

<main class="fixed inset-0 grid w-auto max-w-none grid-rows-[auto_1fr_auto] content-start gap-0 overflow-hidden bg-nuit p-0 font-texte text-blanc">
  {#if etat === 'erreur'}
    <div class={centre}>
      <span class="grid size-[72px] place-items-center rounded-full border border-critique bg-critique"><Icone nom="video-coupee" taille={32} /></span>
      <h1>Appel impossible</h1>
      <p>{erreur}</p>
    </div>
  {:else}
    <header class="z-[2] flex items-center justify-between gap-4 bg-[linear-gradient(180deg,rgba(5,14,28,0.85),rgba(5,14,28,0))] px-4 py-3">
      <div class="grid gap-[0.1rem]">
        <span class="text-[0.8rem] tracking-[0.06em] text-turquoise-clair uppercase">{infos?.clinique ?? 'kassMedical+'}</span>
        <strong>Téléconsultation{infos?.autre ? ` avec ${infos.autre}` : ''}</strong>
      </div>
      <div class="flex items-center gap-3">
        {#if etat === 'en-cours'}
          <span class="inline-flex h-4 items-end gap-[2px]" title="Qualité de la connexion">
            <span class="h-[6px] {barreSignal(1)}"></span>
            <span class="h-[11px] {barreSignal(2)}"></span>
            <span class="h-4 {barreSignal(3)}"></span>
          </span>
          <span class="mono">{duree(maintenant - debutAppel)}</span>
        {/if}
      </div>
    </header>

    <section class="relative min-h-0">
      <!-- svelte-ignore a11y_media_has_caption -->
      <video class="absolute inset-0 size-full bg-nuit object-contain {voixSeule || etat !== 'en-cours' ? 'opacity-0' : ''}" bind:this={videoDistante} autoplay playsinline></video>
      {#if voixSeule || etat !== 'en-cours'}
        <div class={centre}>
          <span class="grid size-[112px] place-items-center rounded-full bg-accent text-[2.4rem] font-medium text-blanc shadow-[0_0_0_10px_rgba(31,111,214,0.18)]">{infos?.autre ? initiales(infos.autre) : '…'}</span>
          {#if etat === 'attente'}
            <h1>{estMedecin() ? `En attente de ${infos?.autre ?? 'votre patient'}` : 'Le médecin va vous appeler'}</h1>
            <p>
              {estMedecin()
                ? autreConnecte
                  ? 'Le patient est connecté, connexion en cours…'
                  : "Le patient n'a pas encore ouvert l'appel. Il le rejoint depuis son espace patient. Vous pouvez écrire la consultation en attendant."
                : 'Restez sur cette page : l\'appel commence dès que le médecin est prêt.'}
            </p>
          {:else if etat === 'termine'}
            <h1>Appel terminé</h1>
            <p>{estMedecin() ? 'Vous pouvez finir la consultation dans kassMedical+.' : 'Merci. Votre ordonnance et les conseils du médecin apparaîtront dans votre espace patient.'}</p>
            {#if estMedecin()}<button class={boutonRappel} onclick={revenir}>Rappeler {infos?.autre}</button>{/if}
          {:else if etat === 'quitte'}
            <h1>Vous avez quitté l'appel</h1>
            <button class={boutonRappel} onclick={revenir}>Rejoindre à nouveau</button>
          {:else if etat === 'en-cours'}
            <h1>{infos?.autre}</h1>
            <p>{voixAuto ? 'Voix seule : la connexion est trop faible pour la vidéo.' : 'Voix seule'}</p>
          {:else}
            <h1>{textesEtat[etat]}</h1>
          {/if}
        </div>
      {/if}
      {#if !sansCamera && !voixSeule}
        <!-- svelte-ignore a11y_media_has_caption -->
        <video class="absolute right-4 bottom-4 z-[2] aspect-video w-[min(30vw,220px)] -scale-x-100 rounded-[12px] border-2 border-blanc/60 bg-nuit-2 object-cover max-[620px]:right-3 max-[620px]:bottom-3 max-[620px]:w-[34vw]" bind:this={videoLocale} autoplay playsinline muted></video>
      {/if}
    </section>

    {#if avis}<p class="fixed bottom-[9.5rem] left-1/2 z-[3] max-w-[calc(100%-2rem)] -translate-x-1/2 rounded-full bg-blanc/95 px-4 py-[0.55rem] text-center text-[0.95rem] text-encre" role="status">{avis}</p>{/if}

    {#if etat !== 'termine' && etat !== 'quitte' && etat !== 'preparation'}
      <nav class="z-[2] flex justify-center gap-5 bg-[linear-gradient(0deg,rgba(5,14,28,0.9),rgba(5,14,28,0))] px-4 pt-4 pb-6 max-[620px]:gap-3" aria-label="Commandes de l'appel">
        <button class="{rond} {microCoupe ? rondCoupe : rondNormal}" onclick={basculerMicro} aria-pressed={microCoupe}
          title={microCoupe ? 'Rétablir le micro' : 'Couper le micro'}>
          <Icone nom={microCoupe ? 'micro-coupe' : 'micro'} taille={26} />
          <span>{microCoupe ? 'Micro coupé' : 'Micro'}</span>
        </button>
        {#if !sansCamera}
          <button class="{rond} {voixSeule ? rondCoupe : rondNormal}" onclick={basculerVoix} aria-pressed={voixSeule}
            title={voixSeule ? 'Revenir à la vidéo' : 'Passer en voix seule'}>
            <Icone nom={voixSeule ? 'video-coupee' : 'video'} taille={26} />
            <span>{voixSeule ? 'Voix seule' : 'Vidéo'}</span>
          </button>
        {/if}
        <button class="{rond} [&_.icone]:bg-raccrocher hover:[&_.icone]:bg-critique" onclick={raccrocher} title={estMedecin() ? "Terminer l'appel" : "Quitter l'appel"}>
          <Icone nom="raccrocher" taille={26} />
          <span>{estMedecin() ? 'Terminer' : 'Quitter'}</span>
        </button>
      </nav>
    {/if}
  {/if}
</main>
