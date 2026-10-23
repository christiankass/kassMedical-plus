<script>
  // Icônes Phosphor (duotone), une par module. Les fichiers SVG sont
  // intégrés au programme : elles s'affichent aussi sans internet.
  import maison from '@phosphor-icons/core/duotone/house-duotone.svg?raw';
  import patients from '@phosphor-icons/core/duotone/users-duotone.svg?raw';
  import agenda from '@phosphor-icons/core/duotone/calendar-dots-duotone.svg?raw';
  import stethoscope from '@phosphor-icons/core/duotone/stethoscope-duotone.svg?raw';
  import flacon from '@phosphor-icons/core/duotone/flask-duotone.svg?raw';
  import lit from '@phosphor-icons/core/duotone/bed-duotone.svg?raw';
  import pilule from '@phosphor-icons/core/duotone/pill-duotone.svg?raw';
  import caisse from '@phosphor-icons/core/duotone/cash-register-duotone.svg?raw';
  import courbe from '@phosphor-icons/core/duotone/chart-line-duotone.svg?raw';
  import reglages from '@phosphor-icons/core/duotone/gear-six-duotone.svg?raw';
  import liste from '@phosphor-icons/core/duotone/list-checks-duotone.svg?raw';
  import batiments from '@phosphor-icons/core/duotone/buildings-duotone.svg?raw';
  import nuage from '@phosphor-icons/core/duotone/cloud-arrow-up-duotone.svg?raw';
  import fleches from '@phosphor-icons/core/duotone/arrows-clockwise-duotone.svg?raw';
  import pouls from '@phosphor-icons/core/duotone/heartbeat-duotone.svg?raw';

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
  };

  let { nom, taille = 20 } = $props();
  let svg = $derived((icones[nom] ?? pouls).replace('<svg ', `<svg width="${taille}" height="${taille}" aria-hidden="true" `));
</script>

<span class="icone">{@html svg}</span>
