<script>
  // Changer son propre mot de passe (personnel de la clinique ou
  // administrateur kassMedical+). En cas d'oubli : l'administrateur
  // kassMedical+, ou le directeur pour son personnel, en donne un nouveau.
  let { changer, onSessionPerdue } = $props();

  let actuel = $state('');
  let nouveau = $state('');
  let confirmation = $state('');
  let erreur = $state('');
  let message = $state('');
  let envoi = $state(false);

  async function enregistrer(ev) {
    ev.preventDefault();
    erreur = '';
    message = '';
    if (nouveau !== confirmation) {
      erreur = 'Les deux nouveaux mots de passe ne sont pas identiques.';
      return;
    }
    envoi = true;
    try {
      await changer(actuel, nouveau);
      message = 'Votre mot de passe est changé. Les autres postes où vous étiez connecté ont été déconnectés.';
      actuel = nouveau = confirmation = '';
    } catch (e) {
      if (e.statut === 401) onSessionPerdue?.(e.message);
      else erreur = e.message;
    } finally {
      envoi = false;
    }
  }
</script>

<div class="pile">
  <div class="titre-page">
    <h1>Mon mot de passe</h1>
    <p class="sous-titre">Choisissez un mot de passe que vous seul connaissez.</p>
  </div>
  <form class="carte pile" style="max-width:520px" onsubmit={enregistrer}>
    {#if message}<p class="succes" role="status" style="margin:0">{message}</p>{/if}
    {#if erreur}<p class="alerte" role="alert" style="margin:0">{erreur}</p>{/if}
    <label class="champ">
      Mot de passe actuel
      <input id="mmdp-actuel" type="password" bind:value={actuel} autocomplete="current-password" required />
    </label>
    <label class="champ">
      Nouveau mot de passe
      <input id="mmdp-nouveau" type="password" bind:value={nouveau} autocomplete="new-password" required />
      <span class="aide">8 caractères au moins, dont un chiffre.</span>
    </label>
    <label class="champ">
      Nouveau mot de passe, une seconde fois
      <input id="mmdp-confirmation" type="password" bind:value={confirmation} autocomplete="new-password" required />
    </label>
    <div class="rangee">
      <button type="submit" disabled={envoi}>{envoi ? 'Enregistrement…' : 'Changer mon mot de passe'}</button>
    </div>
  </form>
</div>
