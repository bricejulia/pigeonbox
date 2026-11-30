<script lang="ts">
	import { toast } from 'svelte-sonner';
	import UserPlus from '@lucide/svelte/icons/user-plus';
	import { api } from '#lib/api/client.js';
	import { problem } from '#lib/api/errors.js';
	import { inboxes } from '#lib/stores/inboxes.svelte.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Select from '#lib/components/ui/native-select/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';

	let { oncreated }: { oncreated: () => void } = $props();

	let open = $state(false);
	let email = $state('');
	let name = $state('');
	let role = $state<'member' | 'admin'>('member');
	let access = $state<Record<string, '' | 'viewer' | 'manager'>>({});
	let saving = $state(false);

	function reset() {
		email = name = '';
		role = 'member';
		access = {};
	}

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		saving = true;
		const grants = Object.entries(access)
			.filter(([, r]) => r !== '')
			.map(([inboxId, r]) => ({ inboxId, role: r as 'viewer' | 'manager' }));
		const { data, error } = await api.POST('/api/v1/users', {
			body: { email: email.trim(), name: name.trim() || undefined, role, grants }
		});
		saving = false;
		if (error || !data) {
			toast.error(problem(error, 'Could not invite user'));
			return;
		}
		toast.success(`${data.email} can now sign in with SSO`);
		open = false;
		reset();
		oncreated();
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Trigger>
		{#snippet child({ props })}
			<Button {...props} size="sm"><UserPlus class="size-4" /> Invite user</Button>
		{/snippet}
	</Dialog.Trigger>
	<Dialog.Content class="sm:max-w-lg">
		<form onsubmit={submit} class="space-y-4">
			<Dialog.Header>
				<Dialog.Title>Invite a user</Dialog.Title>
				<Dialog.Description>
					They sign in with your identity provider using this email. No email is sent: share the
					pigeonbox URL with them.
				</Dialog.Description>
			</Dialog.Header>
			<div class="grid gap-3 sm:grid-cols-2">
				<div class="space-y-1.5 sm:col-span-2">
					<Label for="invite-email">Email</Label>
					<Input
						id="invite-email"
						type="email"
						required
						bind:value={email}
						placeholder="alice@example.com"
					/>
				</div>
				<div class="space-y-1.5">
					<Label for="invite-name">
						Name <span class="text-muted-foreground">(optional)</span>
					</Label>
					<Input id="invite-name" bind:value={name} placeholder="From the identity provider" />
				</div>
				<div class="space-y-1.5">
					<Label for="invite-role">Role</Label>
					<Select.Root id="invite-role" bind:value={role} class="w-full">
						<Select.Option value="member">Member</Select.Option>
						<Select.Option value="admin">Admin — every inbox, users</Select.Option>
					</Select.Root>
				</div>
			</div>
			{#if role === 'member' && inboxes.list.length > 0}
				<fieldset class="space-y-2">
					<legend class="text-sm font-medium">Inbox access</legend>
					<div class="max-h-48 divide-y overflow-y-auto rounded-lg border">
						{#each inboxes.list as inbox (inbox.id)}
							<div class="flex items-center gap-2 px-3 py-1.5">
								<span class="flex-1 truncate text-sm">{inbox.name}</span>
								<Select.Root
									value={access[inbox.id] ?? ''}
									class="h-7"
									aria-label="Access to {inbox.name}"
									onchange={(e: Event) =>
										(access[inbox.id] = (e.currentTarget as HTMLSelectElement).value as
											'' | 'viewer' | 'manager')}
								>
									<Select.Option value="">No access</Select.Option>
									<Select.Option value="viewer">Viewer</Select.Option>
									<Select.Option value="manager">Manager</Select.Option>
								</Select.Root>
							</div>
						{/each}
					</div>
				</fieldset>
			{/if}
			<Dialog.Footer>
				<Button type="submit" disabled={saving || !email.trim()}>Invite</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
