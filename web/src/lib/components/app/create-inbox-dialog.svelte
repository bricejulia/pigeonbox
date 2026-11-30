<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { toast } from 'svelte-sonner';
	import Plus from '@lucide/svelte/icons/plus';
	import { api } from '#lib/api/client.js';
	import { problem } from '#lib/api/errors.js';
	import { inboxes } from '#lib/stores/inboxes.svelte.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';

	let open = $state(false);
	let name = $state('');
	let saving = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		saving = true;
		const { data, error } = await api.POST('/api/v1/inboxes', { body: { name: name.trim() } });
		saving = false;
		if (error || !data) {
			toast.error(problem(error, 'Could not create inbox'));
			return;
		}
		open = false;
		name = '';
		await inboxes.load();
		// Settings show the SMTP credentials to configure right away.
		await goto(resolve('/inboxes/[inboxId]/settings', { inboxId: data.id }));
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Trigger>
		{#snippet child({ props })}
			<Button
				{...props}
				variant="ghost"
				size="icon-xs"
				class="text-muted-foreground"
				aria-label="New inbox"
				title="New inbox"
			>
				<Plus class="size-3.5" />
			</Button>
		{/snippet}
	</Dialog.Trigger>
	<Dialog.Content class="sm:max-w-sm">
		<form onsubmit={submit} class="space-y-4">
			<Dialog.Header>
				<Dialog.Title>New inbox</Dialog.Title>
				<Dialog.Description>It gets its own SMTP credentials, shown next.</Dialog.Description>
			</Dialog.Header>
			<div class="space-y-1.5">
				<Label for="new-inbox-name">Name</Label>
				<Input
					id="new-inbox-name"
					required
					maxlength={100}
					bind:value={name}
					placeholder="Staging"
				/>
			</div>
			<Dialog.Footer>
				<Button type="submit" disabled={saving || !name.trim()}>Create</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
