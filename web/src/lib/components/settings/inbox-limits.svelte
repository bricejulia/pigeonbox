<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { api } from '#lib/api/client.js';
	import { problem } from '#lib/api/errors.js';
	import type { InboxLimits } from '#lib/api/types.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import LimitFields from './limit-fields.svelte';
	import type { LimitDraft } from './limits.js';

	let { inboxId }: { inboxId: string } = $props();

	let limits = $state<InboxLimits | null>(null);
	let draft = $state<LimitDraft>({});
	let saving = $state(false);

	function apply(l: InboxLimits) {
		limits = l;
		draft = {
			maxMessages: l.override.maxMessages,
			ttlSeconds: l.override.ttlSeconds,
			maxMessageBytes: l.override.maxMessageBytes
		};
	}

	$effect(() => {
		const id = inboxId;
		limits = null;
		void api
			.GET('/api/v1/inboxes/{inboxId}/limits', { params: { path: { inboxId: id } } })
			.then((r) => {
				if (id === inboxId && r.data) apply(r.data);
			});
	});

	async function save(body: LimitDraft) {
		saving = true;
		const { data, error } = await api.PUT('/api/v1/inboxes/{inboxId}/limits', {
			params: { path: { inboxId } },
			body
		});
		saving = false;
		if (error || !data) {
			toast.error(problem(error, 'Could not save limits'));
			return;
		}
		apply(data);
		toast.success('Limits saved');
	}
</script>

<section class="space-y-4" aria-labelledby="limits-title">
	<div>
		<h2 id="limits-title" class="text-base font-semibold">Limits</h2>
		<p class="text-sm text-muted-foreground">Leave a field empty to use the default.</p>
	</div>
	{#if limits}
		{#key limits}
			<form
				class="space-y-4"
				onsubmit={(e) => {
					e.preventDefault();
					void save(draft);
				}}
			>
				<LimitFields
					bind:value={draft}
					defaults={limits.defaults}
					serverMax={limits.serverMaxMessageBytes}
				/>
				<div class="flex gap-2">
					<Button type="submit" size="sm" disabled={saving}>Save limits</Button>
					<Button
						type="button"
						variant="ghost"
						size="sm"
						disabled={saving}
						onclick={() => save({})}
					>
						Reset to defaults
					</Button>
				</div>
			</form>
		{/key}
	{:else}
		<p class="text-sm text-muted-foreground">Loading…</p>
	{/if}
</section>
