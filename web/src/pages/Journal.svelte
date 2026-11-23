<script>
  import { onMount } from 'svelte';

  // charger : fonction qui renvoie les entrées (journal de la clinique ou
  // de la plateforme).
  let { charger, onSessionPerdue } = $props();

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
    installation: 'Installation',
    creation_clinique: 'Création de la clinique',
    desactivation_clinique: 'Clinique désactivée',
    suppression_clinique: 'Clinique supprimée',
    modification_parametres: 'Paramètres modifiés',
    modification_compte: 'Compte modifié',
    changement_mot_de_passe: 'Nouveau mot de passe',
    creation_patient: 'Nouveau patient',
    modification_patient: 'Dossier modifié',
    ouverture_dossier: 'Dossier ouvert',
    modification_medicale: 'Partie médicale modifiée',
    ajout_constantes: 'Constantes vitales saisies',
    ajout_document: 'Document joint',
    consultation_document: 'Document consulté',
    mise_a_jour: 'Mise à jour du programme',
    rendez_vous: 'Rendez-vous',
    arrivee_patient: 'Arrivée d’un patient',
    modification_file: 'File d’attente',
    ouverture_consultation: 'Consultation ouverte',
    modification_consultation: 'Consultation modifiée',
    demande_examen: 'Examen demandé',
    demande_avis: 'Avis demandé',
    reponse_avis: 'Avis donné',
    cloture_consultation: 'Consultation clôturée',
    liaison_en_ligne: 'Liaison avec le serveur en ligne',
    creation_abonnement: 'Nouvel abonnement',
    nouvelle_cle_liaison: 'Nouvelle clé de liaison',
    suspension_clinique: 'Clinique suspendue',
    reactivation_clinique: 'Clinique réactivée',
    creation_groupe: 'Nouveau groupe de sites',
    modification_groupe: 'Groupe modifié',
    suppression_groupe: 'Groupe supprimé',
    rangement_site: 'Site rangé dans un groupe',
    reprise_dossier: 'Dossier d\'un autre site ouvert ici',
    fusion_dossier: 'Information prise d\'un autre site (plus récente)',
    acces_groupe: 'Compte d\'un autre site ouvert ici',
    mot_de_passe_groupe: 'Mot de passe changé dans un autre site',
    paiement_essai: 'Paiement mobile d\'essai',
    demande_mobile: 'Demande Mobile Money',
    paiement_abonnement: "Paiement de l'abonnement",
    appel_teleconsultation: 'Appel de téléconsultation',
    tarif_abonnement: "Prix de l'abonnement",
    compte_paiement: 'Compte de paiement kassMedical+',
    redaction_ordonnance: 'Ordonnance rédigée',
    delivrance_ordonnance: 'Ordonnance délivrée',
    vente_comptoir: 'Vente au comptoir',
    admission: 'Admission en hospitalisation',
    transfert: 'Transfert de lit',
    sortie_hospitalisation: 'Sortie d’hospitalisation',
    etat_lit: 'État d’un lit',
    prescription_sejour: 'Traitement prescrit (hospitalisation)',
    arret_traitement: 'Traitement arrêté',
    prise_medicament: 'Prise de médicament notée',
    observation_soins: 'Dossier de soins',
    compte_rendu_operatoire: 'Compte rendu opératoire',
    modele_operatoire: 'Modèle de compte rendu opératoire',
    livraison_pharmacie: 'Livraison reçue',
    ajustement_stock: 'Stock corrigé',
    modification_produit: 'Produit modifié',
    prise_en_charge_examen: 'Examens pris en charge',
    saisie_resultats: 'Résultats saisis',
    validation_resultats: 'Résultats validés',
    consultation_resultats: 'Résultats consultés',
    modification_examen: 'Catalogue des examens modifié',
    creation_facture: 'Facture créée',
    encaissement: 'Encaissement',
    annulation_facture: 'Facture annulée',
    cloture_caisse: 'Caisse clôturée',
    taux_change: 'Taux de change du jour',
  };
  const alertes = ['acces_refuse', 'echec_connexion', 'compte_bloque', 'suspension_clinique', 'annulation_facture'];

  const format = new Intl.DateTimeFormat('fr-FR', { dateStyle: 'short', timeStyle: 'medium' });

  onMount(async () => {
    try {
      entrees = await charger();
    } catch (e) {
      if (e.statut === 401) onSessionPerdue?.(e.message);
      else erreur = e.message;
    }
  });
</script>

{#if erreur}
  <p class="alerte">{erreur}</p>
{:else}
  <div class="tableau">
    <table>
      <thead>
        <tr><th>Date et heure</th><th>Utilisateur</th><th>Action</th><th>Sur quoi</th><th>Adresse</th></tr>
      </thead>
      <tbody>
        {#each entrees as e (e.id)}
          <tr class:refus={alertes.includes(e.action)}>
            <td class="mono">{format.format(new Date(e.horodatage))}</td>
            <td>{e.identifiant}</td>
            <td>{actions[e.action] ?? e.action}</td>
            <td>{e.cible}{e.details ? ` (${e.details})` : ''}</td>
            <td class="mono">{e.adresseIp}</td>
          </tr>
        {:else}
          <tr><td colspan="5" class="vide">Rien n'est encore inscrit au journal.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
