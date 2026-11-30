<script lang="ts">
	import { page } from '$app/state';
	import { inboxes } from '#lib/stores/inboxes.svelte.js';

	const inbox = $derived(inboxes.byId(page.params.inboxId));
</script>

<svelte:head><title>{inbox ? `${inbox.name} · pigeonbox` : 'pigeonbox'}</title></svelte:head>

<div class="flex flex-1 flex-col">
	<header class="flex h-12 items-center border-b px-4">
		<h1 class="truncate font-semibold">{inbox?.name ?? ''}</h1>
	</header>
	{#if inboxes.loaded && !inbox}
		<p class="m-auto text-muted-foreground">Inbox not found.</p>
	{/if}
</div>
