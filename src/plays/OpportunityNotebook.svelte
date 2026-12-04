<script>
  import cases from '../../engine/plays/opportunity-cases.json';
  import { onMount } from 'svelte';
  /** @type {{client: import('./ideas-client.svelte.js').IdeasClient}} */
  let { client } = $props();
  let thesis = $state('');
  let notes = $state([]);
  let message = $state('');
  let busy = $state(false);
  const LIMIT = 500;
  onMount(async () => {
    try { notes = await client.observations(); } catch { message = 'Connect to your desk to read and save observations.'; }
  });
  async function save(event) {
    event.preventDefault();
    if (!thesis.trim() || busy) return;
    busy = true;
    try {
      notes = await client.observations(thesis.trim());
      thesis = '';
      message = 'Saved to this desk.';
    } catch (error) { message = error.message; }
    finally { busy = false; }
  }
</script>
<details class="border-b border-line px-4 py-2 text-sm">
  <summary class="cursor-pointer font-bold text-white">Opportunity notebook</summary>
  <form class="my-3 grid gap-2" onsubmit={save}>
    <label for="opportunity-thesis">What happened, which industry moves, and what would prove it wrong?</label>
    <textarea id="opportunity-thesis" class="border border-line bg-transparent p-2" required maxlength={LIMIT} bind:value={thesis}></textarea>
    <button class="justify-self-start border border-line px-3 py-1" disabled={busy || !thesis.trim()}>Save observation</button>
    <span role="status">{message}</span>
  </form>
  {#each notes as note (note)}<p class="border-t border-line py-2">{note}</p>{/each}
  <h3 class="py-2 font-bold">December 4 casebook</h3>
  {#each cases as item (item.title)}
    <details class="border-t border-line py-2"><summary class="cursor-pointer">{item.title}</summary>
      <p class="pt-2 text-muted">{item.exposure}</p><p>{item.thesis}</p>
    </details>
  {/each}
</details>
