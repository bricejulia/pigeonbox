<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { api } from '#lib/api/client.js';
	import { problem } from '#lib/api/errors.js';
	import { session } from '#lib/stores/session.svelte.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import LimitFields from '#lib/components/settings/limit-fields.svelte';
	import type { LimitDraft } from '#lib/components/settings/limits.js';

	let draft = $state<LimitDraft | null>(null);
	let serverMax = $state(0);
	let saving = $state(false);

	$effect(() => {
		if (!session.isAdmin) return;
		void api.GET('/api/v1/settings/limits').then(({ data }) => {
			if (!data) return;
			serverMax = data.serverMaxMessageBytes;
			draft = {
				maxMessages: data.maxMessages,
				ttlSeconds: data.ttlSeconds,
				maxMessageBytes: data.maxMessageBytes
			};
		});
	});

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!draft?.maxMessages || !draft.ttlSeconds || !draft.maxMessageBytes) return;
		saving = true;
		const { error } = await api.PUT('/api/v1/settings/limits', {
			body: {
				maxMessages: draft.maxMessages,
				ttlSeconds: draft.ttlSeconds,
				maxMessageBytes: draft.maxMessageBytes
			}
		});
		saving = false;
		if (error) toast.error(problem(error, 'Could not save'));
		else toast.success('Default limits saved');
	}
</script>

<svelte:head><title>Settings · pigeonbox</title></svelte:head>

<div class="flex min-w-0 flex-1 flex-col overflow-y-auto">
	<header class="flex h-12 shrink-0 items-center border-b px-4">
		<h1 class="font-semibold">Settings</h1>
	</header>
	{#if !session.isAdmin}
		<p class="m-auto text-muted-foreground">Only admins can change settings.</p>
	{:else}
		<div class="mx-auto w-full max-w-3xl space-y-4 p-4 lg:p-8">
			<div>
				<h2 class="text-base font-semibold">Default inbox limits</h2>
				<p class="text-sm text-muted-foreground">
					Apply to every inbox that doesn't set its own. Size limits apply to SMTP immediately.
				</p>
			</div>
			{#if draft}
				<form class="space-y-4" onsubmit={save}>
					<LimitFields bind:value={draft} {serverMax} required />
					<Button type="submit" size="sm" disabled={saving}>Save defaults</Button>
				</form>
			{:else}
				<p class="text-sm text-muted-foreground">Loading…</p>
			{/if}
		</div>
	{/if}
</div>
