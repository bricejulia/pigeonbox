<script lang="ts">
	import { toast } from 'svelte-sonner';
	import KeyRound from '@lucide/svelte/icons/key-round';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import { api } from '#lib/api/client.js';
	import { problem } from '#lib/api/errors.js';
	import type { CreatedToken } from '#lib/api/types.js';
	import { inboxes } from '#lib/stores/inboxes.svelte.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Select from '#lib/components/ui/native-select/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import CopyButton from '#lib/components/settings/copy-button.svelte';

	let { oncreated }: { oncreated: () => void } = $props();

	let open = $state(false);
	let name = $state('');
	let readOnly = $state(true);
	let allInboxes = $state(true);
	let selected = $state<Record<string, boolean>>({});
	let expires = $state('90');
	let saving = $state(false);
	let created = $state<CreatedToken | null>(null);

	const chosen = $derived(Object.keys(selected).filter((id) => selected[id]));

	function reset() {
		name = '';
		readOnly = true;
		allInboxes = true;
		selected = {};
		expires = '90';
		created = null;
	}

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		saving = true;
		const { data, error } = await api.POST('/api/v1/tokens', {
			body: {
				name: name.trim(),
				readOnly,
				inboxIds: allInboxes ? undefined : chosen,
				expiresInDays: Number(expires) || undefined
			}
		});
		saving = false;
		if (error || !data) {
			toast.error(problem(error, 'Could not create token'));
			return;
		}
		created = data;
		oncreated();
	}

	const example = $derived(
		created
			? `curl -H 'Authorization: Bearer ${created.token}' \\\n  ${location.origin}/api/v1/inboxes`
			: ''
	);
</script>

<Dialog.Root bind:open onOpenChange={(o) => !o && reset()}>
	<Dialog.Trigger>
		{#snippet child({ props })}
			<Button {...props} size="sm"><KeyRound class="size-4" /> New token</Button>
		{/snippet}
	</Dialog.Trigger>
	<Dialog.Content class="sm:max-w-lg">
		{#if created}
			<div class="min-w-0 space-y-4">
				<Dialog.Header>
					<Dialog.Title>Token “{created.name}” created</Dialog.Title>
					<Dialog.Description>Copy it now: it won't be shown again.</Dialog.Description>
				</Dialog.Header>
				<div class="flex items-center gap-2 rounded-lg border bg-muted/40 px-3 py-2">
					<code class="min-w-0 flex-1 truncate font-mono text-xs" data-testid="new-token">
						{created.token}
					</code>
					<CopyButton value={created.token} label="Copy token" />
				</div>
				<p class="flex items-start gap-1.5 text-xs text-amber-700 dark:text-amber-300">
					<TriangleAlert class="mt-0.5 size-3.5 shrink-0" />
					Anyone with this token acts as you{created.readOnly ? ' (read-only)' : ''}. Store it as a
					secret.
				</p>
				<div class="space-y-1">
					<div class="flex items-center justify-between text-xs text-muted-foreground">
						<span>Try it</span>
						<CopyButton value={example} label="Copy example" />
					</div>
					<pre
						class="overflow-x-auto rounded-lg border bg-muted/40 p-3 font-mono text-xs">{example}</pre>
				</div>
				<Dialog.Footer>
					<Button onclick={() => (open = false)}>Done</Button>
				</Dialog.Footer>
			</div>
		{:else}
			<form onsubmit={submit} class="min-w-0 space-y-4">
				<Dialog.Header>
					<Dialog.Title>New API token</Dialog.Title>
					<Dialog.Description>
						For tests and scripts reading caught mail. It acts as you and can only be narrowed.
					</Dialog.Description>
				</Dialog.Header>
				<div class="space-y-1.5">
					<Label for="token-name">Name</Label>
					<Input
						id="token-name"
						required
						maxlength={100}
						bind:value={name}
						placeholder="CI end-to-end tests"
					/>
				</div>
				<div class="flex items-start gap-2">
					<Checkbox id="token-ro" bind:checked={readOnly} />
					<div class="grid gap-0.5">
						<Label for="token-ro">Read-only</Label>
						<p class="text-xs text-muted-foreground">
							Can read messages; cannot delete or change anything.
						</p>
					</div>
				</div>
				<fieldset class="space-y-2">
					<legend class="text-sm font-medium">Inboxes</legend>
					<div class="flex items-center gap-2">
						<Checkbox id="token-all" bind:checked={allInboxes} />
						<Label for="token-all" class="font-normal">All inboxes I can access</Label>
					</div>
					{#if !allInboxes}
						<div class="max-h-40 divide-y overflow-y-auto rounded-lg border">
							{#each inboxes.list as inbox (inbox.id)}
								<label class="flex items-center gap-2 px-3 py-1.5 text-sm">
									<Checkbox
										checked={selected[inbox.id] ?? false}
										onCheckedChange={(v: boolean) => (selected[inbox.id] = v)}
									/>
									{inbox.name}
								</label>
							{/each}
						</div>
					{/if}
				</fieldset>
				<div class="space-y-1.5">
					<Label for="token-exp">Expires</Label>
					<Select.Root id="token-exp" bind:value={expires} class="w-full">
						<Select.Option value="30">In 30 days</Select.Option>
						<Select.Option value="90">In 90 days</Select.Option>
						<Select.Option value="365">In 1 year</Select.Option>
						<Select.Option value="0">Never</Select.Option>
					</Select.Root>
				</div>
				<Dialog.Footer>
					<Button
						type="submit"
						disabled={saving || !name.trim() || (!allInboxes && chosen.length === 0)}
					>
						Create token
					</Button>
				</Dialog.Footer>
			</form>
		{/if}
	</Dialog.Content>
</Dialog.Root>
