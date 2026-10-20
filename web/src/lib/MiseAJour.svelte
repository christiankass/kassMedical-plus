<script>
  import { onMount } from 'svelte';
  import { api } from './api.js';

  // Bandeau « Nouvelle version disponible » pour le directeur et
  // l'administrateur kassMedical+. L'installation redémarre le serveur :
  // la page attend qu'il revienne, puis se recharge toute seule.
  let { charger, installer } = $props();

  let etat = $state(null);
  let confirmation = $state(false);
  let installation = $state(false);
  let erreur = $state('');

  onMount(() => {
    lire();
    const t = setInterval(lire, 10 * 60 * 1000);
    return () => clearInterval(t);
  });

  async function lire() {
    try {
      etat = await charger();
    } catch {
      etat = null;
    }
  }

  async function installerMaintenant() {
    erreur = '';
    confirmation = false;
    installation = true;
    const cible = etat.disponible.numero;
    try {
      await installer();
    } catch (e) {
      installation = false;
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
      setTimeout(attendre, 2000);
    };
    setTimeout(attendre, 2000);
  }
</script>

{#if installation}
  <div class="bandeau-maj" role="status">
    <strong>Installation de la nouvelle version…</strong>
    <span>Le serveur redémarre. La page se rechargera toute seule dans quelques instants.</span>
  </div>
{:else if erreur}
  <p class="alerte" role="alert">{erreur}</p>
{:else if etat?.disponible}
  <div class="bandeau-maj">
    <div class="pile" style="gap:0.15rem">
      <strong>Nouvelle version de kassMedical+ disponible (n° {etat.disponible.numero})</strong>
      {#if etat.disponible.notes}<span class="petit">{etat.disponible.notes}</span>{/if}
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
