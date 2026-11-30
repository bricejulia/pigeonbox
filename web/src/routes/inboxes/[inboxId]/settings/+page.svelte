<script lang="ts">
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import { toast } from 'svelte-sonner';
	import ArrowLeft from '@lucide/svelte/icons/arrow-left';
	import UserPlus from '@lucide/svelte/icons/user-plus';
	import X from '@lucide/svelte/icons/x';
	import { api } from '#lib/api/client.js';
	import { problem } from '#lib/api/errors.js';
	import type { InboxMember } from '#lib/api/types.js';
	import { inboxes } from '#lib/stores/inboxes.svelte.js';
	import { session } from '#lib/stores/session.svelte.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import * as Select from '#lib/components/ui/native-select/index.js';
	import ConfirmDialog from '#lib/components/app/confirm-dialog.svelte';
	import SmtpCredentials from '#lib/components/settings/smtp-credentials.svelte';
	import InboxLimits from '#lib/components/settings/inbox-limits.svelte';
	import { goto } from '$app/navigation';

	type Role = 'viewer' | 'manager';

	const inboxId = $derived(page.params.inboxId ?? '');
	const inbox = $derived(inboxes.byId(inboxId));

	let members = $state<InboxMember[]>([]);
	let status = $state<'loading' | 'ready' | 'denied'>('loading');
	let email = $state('');
	let role = $state<Role>('viewer');
	let adding = $state(false);
	let removing = $state<InboxMember | null>(null);
	let confirmOpen = $state(false);

	const path = $derived({ params: { path: { inboxId } } });

	async function load() {
		const { data, response } = await api.GET('/api/v1/inboxes/{inboxId}/members', path);
		if (data) {
			members = data.members ?? [];
			status = 'ready';
		} else {
			status = response.status === 403 || response.status === 404 ? 'denied' : 'ready';
		}
	}

	$effect(() => {
		void inboxId;
		status = 'loading';
		void load();
	});

	// Editable copy of the name, reset when the inbox (or its name) changes.
	let name = $derived(inbox?.name ?? '');
	let deleteOpen = $state(false);

	async function rename(e: SubmitEvent) {
		e.preventDefault();
		const { error } = await api.PATCH('/api/v1/inboxes/{inboxId}', {
			...path,
			body: { name: name.trim() }
		});
		if (error) toast.error(problem(error, 'Could not rename'));
		else {
			toast.success('Inbox renamed');
			await inboxes.load();
		}
	}

	async function deleteInbox() {
		const { error } = await api.DELETE('/api/v1/inboxes/{inboxId}', path);
		if (error) {
			toast.error(problem(error, 'Could not delete inbox'));
			return;
		}
		toast.success('Inbox deleted');
		await inboxes.load();
		await goto(resolve('/'));
	}

	async function add(e: SubmitEvent) {
		e.preventDefault();
		adding = true;
		const { data, error } = await api.POST('/api/v1/inboxes/{inboxId}/members', {
			...path,
			body: { email: email.trim(), role }
		});
		adding = false;
		if (error || !data) {
			toast.error(problem(error, 'Could not add member'));
			return;
		}
		toast.success(`${data.email} can now ${role === 'manager' ? 'manage' : 'view'} this inbox`);
		email = '';
		role = 'viewer';
		await load();
	}

	async function setRole(m: InboxMember, next: Role) {
		const { error } = await api.PUT('/api/v1/inboxes/{inboxId}/members/{userId}', {
			params: { path: { inboxId, userId: m.userId } },
			body: { role: next }
		});
		if (error) toast.error(problem(error, 'Could not change role'));
		await load();
	}

	async function remove() {
		if (!removing) return;
		const { error } = await api.DELETE('/api/v1/inboxes/{inboxId}/members/{userId}', {
			params: { path: { inboxId, userId: removing.userId } }
		});
		if (error) toast.error(problem(error, 'Could not remove member'));
		else toast.success(`Removed ${removing.email}`);
		removing = null;
		await load();
	}
</script>

<svelte:head>
	<title>{inbox ? `${inbox.name} settings · pigeonbox` : 'pigeonbox'}</title>
</svelte:head>

<div class="flex min-w-0 flex-1 flex-col overflow-y-auto">
	<header class="flex h-12 shrink-0 items-center gap-2 border-b px-4">
		<Button
			href={resolve('/inboxes/[inboxId]/(mail)', { inboxId })}
			variant="ghost"
			size="icon-sm"
			aria-label="Back to inbox"
		>
			<ArrowLeft class="size-4" />
		</Button>
		<h1 class="truncate font-semibold">
			{inbox?.name ?? ''} <span class="text-muted-foreground">· Settings</span>
		</h1>
	</header>

	{#if status === 'denied'}
		<p class="m-auto text-muted-foreground">Only managers of this inbox can change its settings.</p>
	{:else}
		<div class="mx-auto w-full max-w-3xl space-y-10 p-4 lg:p-8">
			<section class="space-y-3" aria-labelledby="general-title">
				<h2 id="general-title" class="text-base font-semibold">General</h2>
				<form class="flex gap-2" onsubmit={rename}>
					<Input
						bind:value={name}
						required
						maxlength={100}
						class="h-8 max-w-sm"
						aria-label="Inbox name"
					/>
					<Button
						type="submit"
						size="sm"
						variant="outline"
						disabled={!name.trim() || name.trim() === inbox?.name}
					>
						Rename
					</Button>
				</form>
			</section>

			<SmtpCredentials {inboxId} />

			<InboxLimits {inboxId} />

			<section class="space-y-4" aria-labelledby="members-title">
				<div>
					<h2 id="members-title" class="text-base font-semibold">Members</h2>
					<p class="text-sm text-muted-foreground">
						Viewers read messages. Managers also delete messages, change settings and manage
						members. Admins can access every inbox and aren't listed.
					</p>
				</div>

				<form class="flex flex-wrap gap-2" onsubmit={add}>
					<Input
						type="email"
						required
						bind:value={email}
						placeholder="colleague@example.com"
						class="h-8 min-w-56 flex-1"
						aria-label="Email of the user to add"
					/>
					<Select.Root bind:value={role} class="h-8" aria-label="Role">
						<Select.Option value="viewer">Viewer</Select.Option>
						<Select.Option value="manager">Manager</Select.Option>
					</Select.Root>
					<Button type="submit" size="sm" disabled={adding || !email.trim()}>
						<UserPlus class="size-4" /> Add
					</Button>
				</form>
				<p class="text-xs text-muted-foreground">
					Only invited users can be added. {#if session.isAdmin}Invite people from the
						<a href={resolve('/users')} class="underline">Users</a> page.{:else}Ask an admin to
						invite someone new.{/if}
				</p>

				<div class="rounded-lg border">
					<Table.Root>
						<Table.Header>
							<Table.Row>
								<Table.Head>User</Table.Head>
								<Table.Head class="w-36">Role</Table.Head>
								<Table.Head class="w-12"><span class="sr-only">Actions</span></Table.Head>
							</Table.Row>
						</Table.Header>
						<Table.Body>
							{#if status === 'loading'}
								<Table.Row>
									<Table.Cell colspan={3} class="text-muted-foreground">Loading…</Table.Cell>
								</Table.Row>
							{:else if members.length === 0}
								<Table.Row>
									<Table.Cell colspan={3} class="text-muted-foreground">
										No members yet: only admins can see this inbox.
									</Table.Cell>
								</Table.Row>
							{/if}
							{#each members as m (m.userId)}
								<Table.Row>
									<Table.Cell>
										<div class="flex items-center gap-2">
											<span class="truncate font-medium">{m.name || m.email}</span>
											{#if !m.active}<Badge variant="secondary">deactivated</Badge>{/if}
										</div>
										{#if m.name}<div class="truncate text-xs text-muted-foreground">
												{m.email}
											</div>{/if}
									</Table.Cell>
									<Table.Cell>
										<Select.Root
											value={m.role}
											class="h-7"
											aria-label="Role of {m.email}"
											onchange={(e: Event) =>
												setRole(m, (e.currentTarget as HTMLSelectElement).value as Role)}
										>
											<Select.Option value="viewer">Viewer</Select.Option>
											<Select.Option value="manager">Manager</Select.Option>
										</Select.Root>
									</Table.Cell>
									<Table.Cell>
										<Button
											variant="ghost"
											size="icon-sm"
											aria-label="Remove {m.email}"
											onclick={() => {
												removing = m;
												confirmOpen = true;
											}}
										>
											<X class="size-4" />
										</Button>
									</Table.Cell>
								</Table.Row>
							{/each}
						</Table.Body>
					</Table.Root>
				</div>
			</section>

			{#if session.isAdmin}
				<section
					class="space-y-3 rounded-lg border border-destructive/30 p-4"
					aria-labelledby="danger-title"
				>
					<h2 id="danger-title" class="text-base font-semibold">Delete inbox</h2>
					<p class="text-sm text-muted-foreground">
						Deletes every message and stops its SMTP credentials from working. This cannot be
						undone.
					</p>
					<Button variant="destructive" size="sm" onclick={() => (deleteOpen = true)}>
						Delete inbox
					</Button>
				</section>
			{/if}
		</div>
	{/if}
</div>

<ConfirmDialog
	bind:open={deleteOpen}
	title="Delete “{inbox?.name ?? ''}”?"
	description="All its messages are deleted and apps sending with its credentials will be rejected."
	action="Delete inbox"
	onconfirm={deleteInbox}
/>

<ConfirmDialog
	bind:open={confirmOpen}
	title="Remove {removing?.email ?? ''}?"
	description="They will lose access to this inbox immediately."
	action="Remove"
	onconfirm={remove}
/>
