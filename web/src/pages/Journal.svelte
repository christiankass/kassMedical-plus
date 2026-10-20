<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';

  let { onSessionPerdue } = $props();

  let entrees = $state([]);
  let erreur = $state('');

  const actions = {
    connexion: 'Connexion',
    echec_connexion: 'Échec de connexion',
    compte_bloque: 'Compte bloqué',
    deconnexion: 'Déconnexion',
    session_expiree: 'Session expirée',
    ouverture_page: 'Ouverture de page',
    acces_refuse: 'Accès refusé',
    creation_compte: 'Création de compte',
  };

  const format = new Intl.DateTimeFormat('fr-FR', { dateStyle: 'short', timeStyle: 'medium' });

  onMount(async () => {
    try {
      entrees = await api.journal();
    } catch (e) {
      if (e.statut === 401) onSessionPerdue(e.message);
      else erreur = e.message;
    }
  });
</script>

{#if erreur}
  <p class="alerte">{erreur}</p>
{:else}
  <div class="carte tableau">
    <table>
      <thead>
        <tr><th>Date et heure</th><th>Utilisateur</th><th>Action</th><th>Page ou compte</th><th>Adresse</th></tr>
      </thead>
      <tbody>
        {#each entrees as e (e.id)}
          <tr class:refus={e.action === 'acces_refuse' || e.action === 'echec_connexion' || e.action === 'compte_bloque'}>
            <td>{format.format(new Date(e.horodatage))}</td>
            <td>{e.identifiant}</td>
            <td>{actions[e.action] ?? e.action}</td>
            <td>{e.cible}{e.details ? ` (${e.details})` : ''}</td>
            <td>{e.adresseIp}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
