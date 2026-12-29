<script>
  // Encadré fin pour suivre une opération en cours (paiement…).
  let { class: classe = '', children, ...autres } = $props();
</script>

<div class="grid content-start gap-[0.3rem] rounded-md border border-trait p-3 {classe}" {...autres}>{@render children?.()}</div>
