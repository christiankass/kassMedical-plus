<script>
  import { onMount } from 'svelte';
  import { api } from './api.js';
  import { maj, lireMiseAJour } from './miseajour.svelte.js';

  // Bandeau « Nouvelle version disponible » pour le directeur et
  // l'administrateur kassMedical+. L'installation redémarre le serveur :
  // la page attend qu'il revienne, puis se recharge toute seule.
  let { charger, installer, onSessionPerdue } = $props();

  let confirmation = $state(false);
  let installation = $state(false);
  let erreur = $state('');
  // Avancement du téléchargement (0 à 100), null tant qu'il n'est pas connu.
  let pourcent = $state(null);

  onMount(() => {
    lire();
    const t = setInterval(lire, 10 * 60 * 1000);
    return () => clearInterval(t);
  });

  const lire = () => lireMiseAJour(charger, false, onSessionPerdue);

  async function installerMaintenant() {
    erreur = '';
    confirmation = false;
    installation = true;
    pourcent = 0;
    const cible = maj.etat.disponible.numero;
    try {
      await installer();
    } catch (e) {
      installation = false;
      if (e.statut === 401 && onSessionPerdue) {
        onSessionPerdue(e.message);
        return;
      }
      erreur = e.message;
      return;
    }
    // Le serveur télécharge, s'arrête puis redémarre avec la nouvelle version.
    const debut = Date.now();
    const attendre = async () => {
      try {
        const c = await api.config();
        if (c.version >= cible) {
          location.reload();
          return;
        }
        const e = await charger().catch(() => null);
        if (e?.total > 0) pourcent = Math.min(100, Math.floor((e.telecharge * 100) / e.total));
        if (e && !e.enCours && e.erreur) {
          installation = false;
          erreur = `La mise à jour a échoué : ${e.erreur}. La version actuelle continue de fonctionner.`;
          return;
        }
      } catch {}
      if (Date.now() - debut > 5 * 60 * 1000) {
        installation = false;
        erreur = "Le serveur ne répond plus. Vérifiez la fenêtre noire de kassMedical+ sur l'ordinateur serveur.";
        return;
      }
      setTimeout(attendre, 1000);
    };
    setTimeout(attendre, 1000);
  }
</script>

{#if installation}
  <div class="bandeau-maj" role="status">
    <div class="pile" style="gap:0.4rem;flex:1;min-width:min(100%,260px)">
      {#if pourcent !== null && pourcent < 100}
        <div class="rangee" style="justify-content:space-between">
          <strong>Téléchargement de la nouvelle version…</strong>
          <span class="mono">{pourcent} %</span>
        </div>
        <div class="progression" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow={pourcent}>
          <span style="width:{pourcent}%"></span>
        </div>
      {:else}
        <strong>Installation de la nouvelle version…</strong>
        <span>Le serveur redémarre. La page se rechargera toute seule dans quelques instants.</span>
      {/if}
    </div>
  </div>
{:else if erreur}
  <p class="alerte" role="alert">{erreur}</p>
{:else if maj.etat?.disponible}
  <div class="bandeau-maj">
    <div class="pile" style="gap:0.15rem">
      <strong>Nouvelle version de kassMedical+ disponible (n° {maj.etat.disponible.numero})</strong>
      {#if maj.etat.disponible.notes}<span class="petit">{maj.etat.disponible.notes}</span>{/if}
    </div>
    {#if confirmation}
      <div class="rangee">
        <span class="petit">Tous les postes seront coupés quelques secondes. Les bases sont sauvegardées avant.</span>
        <button class="petit-bouton" onclick={installerMaintenant}>Oui, installer</button>
        <button class="discret petit-bouton" onclick={() => (confirmation = false)}>Plus tard</button>
      </div>
    {:else}
      <button class="petit-bouton" onclick={() => (confirmation = true)}>Installer maintenant</button>
    {/if}
  </div>
{/if}
