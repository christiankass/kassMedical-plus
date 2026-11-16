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
</script>

<main class="appel" class:voix={voixSeule || etat !== 'en-cours'}>
  {#if etat === 'erreur'}
    <div class="centre-appel">
      <span class="pastille alerte"><Icone nom="video-coupee" taille={32} /></span>
      <h1>Appel impossible</h1>
      <p>{erreur}</p>
    </div>
  {:else}
    <header class="barre-haut">
      <div class="pile-haut">
        <span class="clinique">{infos?.clinique ?? 'kassMedical+'}</span>
        <strong>Téléconsultation{infos?.autre ? ` avec ${infos.autre}` : ''}</strong>
      </div>
      <div class="rangee-haut">
        {#if etat === 'en-cours'}
          <span class="qualite q-{qualite}" title="Qualité de la connexion">
            <span></span><span></span><span></span>
          </span>
          <span class="mono">{duree(maintenant - debutAppel)}</span>
        {/if}
      </div>
    </header>

    <section class="scene">
      <!-- svelte-ignore a11y_media_has_caption -->
      <video class="distante" bind:this={videoDistante} autoplay playsinline></video>
      {#if voixSeule || etat !== 'en-cours'}
        <div class="centre-appel">
          <span class="avatar">{infos?.autre ? initiales(infos.autre) : '…'}</span>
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
            {#if estMedecin()}<button class="rappel" onclick={revenir}>Rappeler {infos?.autre}</button>{/if}
          {:else if etat === 'quitte'}
            <h1>Vous avez quitté l'appel</h1>
            <button class="rappel" onclick={revenir}>Rejoindre à nouveau</button>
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
        <video class="locale" bind:this={videoLocale} autoplay playsinline muted></video>
      {/if}
    </section>

    {#if avis}<p class="avis" role="status">{avis}</p>{/if}

    {#if etat !== 'termine' && etat !== 'quitte' && etat !== 'preparation'}
      <nav class="commandes" aria-label="Commandes de l'appel">
        <button class="rond" class:coupe={microCoupe} onclick={basculerMicro} aria-pressed={microCoupe}
          title={microCoupe ? 'Rétablir le micro' : 'Couper le micro'}>
          <Icone nom={microCoupe ? 'micro-coupe' : 'micro'} taille={26} />
          <span>{microCoupe ? 'Micro coupé' : 'Micro'}</span>
        </button>
        {#if !sansCamera}
          <button class="rond" class:coupe={voixSeule} onclick={basculerVoix} aria-pressed={voixSeule}
            title={voixSeule ? 'Revenir à la vidéo' : 'Passer en voix seule'}>
            <Icone nom={voixSeule ? 'video-coupee' : 'video'} taille={26} />
            <span>{voixSeule ? 'Voix seule' : 'Vidéo'}</span>
          </button>
        {/if}
        <button class="rond raccrocher" onclick={raccrocher} title={estMedecin() ? "Terminer l'appel" : "Quitter l'appel"}>
          <Icone nom="raccrocher" taille={26} />
          <span>{estMedecin() ? 'Terminer' : 'Quitter'}</span>
        </button>
      </nav>
    {/if}
  {/if}
</main>

<style>
  .appel {
    position: fixed; inset: 0; display: grid; grid-template-rows: auto 1fr auto; gap: 0; background: #0b1a2e; color: #fff;
    font-family: var(--f-texte); overflow: hidden; padding: 0; max-width: none; width: auto;
  }
  .barre-haut { display: flex; justify-content: space-between; align-items: center; gap: 1rem; padding: 0.75rem 1rem; z-index: 2;
    background: linear-gradient(180deg, rgba(5, 14, 28, 0.85), rgba(5, 14, 28, 0)); }
  .pile-haut { display: grid; gap: 0.1rem; }
  .clinique { font-size: 0.8rem; letter-spacing: 0.06em; text-transform: uppercase; color: #9fd8e2; }
  .rangee-haut { display: flex; align-items: center; gap: 0.75rem; }
  .scene { position: relative; min-height: 0; }
  .distante { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: contain; background: #0b1a2e; }
  .voix .distante { opacity: 0; }
  .locale {
    position: absolute; right: 1rem; bottom: 1rem; width: min(30vw, 220px); aspect-ratio: 16 / 9; object-fit: cover;
    border-radius: 12px; border: 2px solid rgba(255, 255, 255, 0.6); background: #12263f; transform: scaleX(-1); z-index: 2;
  }
  .centre-appel {
    position: absolute; inset: 0; display: grid; place-content: center; justify-items: center; gap: 0.75rem; padding: 1.5rem;
    text-align: center; z-index: 1;
  }
  .centre-appel h1 { color: #fff; font-size: 1.5rem; font-weight: 500; }
  .centre-appel p { color: #d5e3ee; max-width: 32rem; }
  .avatar {
    display: grid; place-items: center; width: 112px; height: 112px; border-radius: 999px; font-size: 2.4rem; font-weight: 500;
    background: #1f6fd6; color: #fff; box-shadow: 0 0 0 10px rgba(31, 111, 214, 0.18);
  }
  .attente .avatar, .appel:not(.voix) .avatar { animation: none; }
  .pastille { display: grid; place-items: center; width: 72px; height: 72px; border-radius: 999px; background: #b42318; }
  .commandes { display: flex; justify-content: center; gap: 1.25rem; padding: 1rem 1rem 1.5rem; z-index: 2;
    background: linear-gradient(0deg, rgba(5, 14, 28, 0.9), rgba(5, 14, 28, 0)); }
  .rond {
    display: grid; justify-items: center; gap: 0.3rem; min-width: 72px; padding: 0; background: none; border: 0; color: #fff;
    font: inherit; font-size: 0.8rem; cursor: pointer; box-shadow: none;
  }
  .rond :global(.icone) {
    display: grid; place-items: center; width: 60px; height: 60px; border-radius: 999px; background: rgba(255, 255, 255, 0.16);
  }
  .rond:hover :global(.icone) { background: rgba(255, 255, 255, 0.26); }
  .rond.coupe :global(.icone) { background: #fff; color: #0b1a2e; }
  .raccrocher :global(.icone) { background: #d92d20; }
  .raccrocher:hover :global(.icone) { background: #b42318; }
  .rond:focus-visible :global(.icone) { outline: 3px solid #9fd8e2; outline-offset: 2px; }
  .rappel { margin-top: 0.5rem; background: #1f6fd6; color: #fff; border: 0; border-radius: 999px; padding: 0.7rem 1.4rem; font: inherit; cursor: pointer; }
  .avis {
    position: fixed; left: 50%; bottom: 9.5rem; transform: translateX(-50%); max-width: calc(100% - 2rem); z-index: 3;
    background: rgba(255, 255, 255, 0.95); color: #0d2142; padding: 0.55rem 1rem; border-radius: 999px; font-size: 0.95rem; text-align: center;
  }
  .qualite { display: inline-flex; align-items: flex-end; gap: 2px; height: 16px; }
  .qualite span { width: 4px; background: rgba(255, 255, 255, 0.3); border-radius: 1px; }
  .qualite span:nth-child(1) { height: 6px; }
  .qualite span:nth-child(2) { height: 11px; }
  .qualite span:nth-child(3) { height: 16px; }
  .q-bonne span { background: #4ade80; }
  .q-moyenne span:nth-child(-n + 2) { background: #facc15; }
  .q-faible span:nth-child(1) { background: #f87171; }
  @media (max-width: 620px) {
    .locale { width: 34vw; right: 0.75rem; bottom: 0.75rem; }
    .commandes { gap: 0.75rem; }
    .centre-appel h1 { font-size: 1.25rem; }
  }
</style>
