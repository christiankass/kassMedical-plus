<script>
  // Icônes Phosphor (trait épais, sans fond), une par module. Les fichiers SVG sont
  // intégrés au programme : elles s'affichent aussi sans internet.
  import maison from '@phosphor-icons/core/bold/house-bold.svg?raw';
  import patients from '@phosphor-icons/core/bold/users-bold.svg?raw';
  import agenda from '@phosphor-icons/core/bold/calendar-dots-bold.svg?raw';
  import stethoscope from '@phosphor-icons/core/bold/stethoscope-bold.svg?raw';
  import flacon from '@phosphor-icons/core/bold/flask-bold.svg?raw';
  import lit from '@phosphor-icons/core/bold/bed-bold.svg?raw';
  import pilule from '@phosphor-icons/core/bold/pill-bold.svg?raw';
  import caisse from '@phosphor-icons/core/bold/cash-register-bold.svg?raw';
  import courbe from '@phosphor-icons/core/bold/chart-line-bold.svg?raw';
  import reglages from '@phosphor-icons/core/bold/gear-six-bold.svg?raw';
  import liste from '@phosphor-icons/core/bold/list-checks-bold.svg?raw';
  import batiments from '@phosphor-icons/core/bold/buildings-bold.svg?raw';
  import nuage from '@phosphor-icons/core/bold/cloud-arrow-up-bold.svg?raw';
  import fleches from '@phosphor-icons/core/bold/arrows-clockwise-bold.svg?raw';
  import globe from '@phosphor-icons/core/bold/globe-bold.svg?raw';
  import alerte from '@phosphor-icons/core/bold/warning-circle-bold.svg?raw';
  import fenetre from '@phosphor-icons/core/bold/app-window-bold.svg?raw';
  import camera from '@phosphor-icons/core/bold/video-camera-bold.svg?raw';
  import cameraCoupee from '@phosphor-icons/core/bold/video-camera-slash-bold.svg?raw';
  import micro from '@phosphor-icons/core/bold/microphone-bold.svg?raw';
  import microCoupe from '@phosphor-icons/core/bold/microphone-slash-bold.svg?raw';
  import raccrocher from '@phosphor-icons/core/bold/phone-x-bold.svg?raw';
  import pouls from '@phosphor-icons/core/bold/heartbeat-bold.svg?raw';

  const icones = {
    accueil: maison,
    patients,
    'rendez-vous': agenda,
    consultations: stethoscope,
    laboratoire: flacon,
    hospitalisation: lit,
    pharmacie: pilule,
    caisse,
    statistiques: courbe,
    parametres: reglages,
    journal: liste,
    cliniques: batiments,
    'en-ligne': nuage,
    'mise-a-jour': fleches,
    internet: globe,
    alerte,
    application: fenetre,
    video: camera,
    'video-coupee': cameraCoupee,
    micro,
    'micro-coupe': microCoupe,
    raccrocher,
  };

  let { nom, taille = 20 } = $props();
  let svg = $derived((icones[nom] ?? pouls).replace('<svg ', `<svg width="${taille}" height="${taille}" aria-hidden="true" `));
</script>

<span class="icone">{@html svg}</span>
