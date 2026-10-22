<script>
  import logo from '../assets/logo.svg';
  let { href = '#/' } = $props();
</script>

<a class="marque" {href}>
  <img class="logo" src={logo} alt="" />
  <span class="nom">kassMedical<span class="plus">+</span></span>
</a>
