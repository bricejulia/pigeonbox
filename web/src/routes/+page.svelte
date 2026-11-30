<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import Bird from '@lucide/svelte/icons/bird';
	import { inboxes } from '#lib/stores/inboxes.svelte.js';
	import { session } from '#lib/stores/session.svelte.js';

	// Open the first inbox; stay here only when there is none.
	$effect(() => {
		const first = inboxes.list[0];
		if (first)
			void goto(resolve('/inboxes/[inboxId]/(mail)', { inboxId: first.id }), { replace: true });
	});
</script>

{#if inboxes.loaded && inboxes.list.length === 0}
	<div class="flex flex-1 flex-col items-center justify-center gap-3 p-8 text-center">
		<Bird class="size-10 text-muted-foreground" />
		{#if session.isAdmin}
			<h1 class="text-lg font-semibold">No inboxes yet</h1>
			<p class="max-w-sm text-muted-foreground">
				Create one with <code class="rounded bg-muted px-1 py-0.5">
					pigeonbox inbox create &lt;name&gt;
				</code>, or start the server with
				<code class="rounded bg-muted px-1 py-0.5">--smtp-default-inbox</code>.
			</p>
		{:else}
			<h1 class="text-lg font-semibold">No inbox shared with you yet</h1>
			<p class="max-w-sm text-muted-foreground">
				Ask an admin or an inbox manager to give you access.
			</p>
		{/if}
	</div>
{:else if inboxes.error}
	<p class="m-auto text-destructive">{inboxes.error}</p>
{/if}
