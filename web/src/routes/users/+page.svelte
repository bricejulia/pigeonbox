<script lang="ts">
	import { toast } from 'svelte-sonner';
	import Ellipsis from '@lucide/svelte/icons/ellipsis';
	import { api } from '#lib/api/client.js';
	import { problem } from '#lib/api/errors.js';
	import type { User } from '#lib/api/types.js';
	import { shortDate } from '#lib/format.js';
	import { session } from '#lib/stores/session.svelte.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import * as Select from '#lib/components/ui/native-select/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import InviteUserDialog from '#lib/components/app/invite-user-dialog.svelte';
	import ConfirmDialog from '#lib/components/app/confirm-dialog.svelte';

	let users = $state<User[]>([]);
	let loaded = $state(false);
	let deleting = $state<User | null>(null);
	let confirmOpen = $state(false);

	async function load() {
		const { data } = await api.GET('/api/v1/users');
		users = data?.users ?? [];
		loaded = true;
	}

	$effect(() => {
		if (session.isAdmin) void load();
	});

	async function update(
		u: User,
		body: { role?: 'admin' | 'member'; active?: boolean },
		done: string
	) {
		const { error } = await api.PATCH('/api/v1/users/{id}', {
			params: { path: { id: u.id } },
			body
		});
		if (error) toast.error(problem(error, 'Could not update user'));
		else toast.success(done);
		await load();
	}

	async function remove() {
		if (!deleting) return;
		const { error } = await api.DELETE('/api/v1/users/{id}', {
			params: { path: { id: deleting.id } }
		});
		if (error) toast.error(problem(error, 'Could not delete user'));
		else toast.success(`Deleted ${deleting.email}`);
		deleting = null;
		await load();
	}

	const statusVariant = {
		pending: 'outline',
		active: 'secondary',
		deactivated: 'destructive'
	} as const;
</script>

<svelte:head><title>Users · pigeonbox</title></svelte:head>

<div class="flex min-w-0 flex-1 flex-col overflow-y-auto">
	<header class="flex h-12 shrink-0 items-center gap-2 border-b px-4">
		<h1 class="font-semibold">Users</h1>
		{#if session.isAdmin}
			<div class="ml-auto"><InviteUserDialog oncreated={load} /></div>
		{/if}
	</header>

	{#if !session.isAdmin}
		<p class="m-auto text-muted-foreground">Only admins can manage users.</p>
	{:else}
		<div class="mx-auto w-full max-w-4xl space-y-4 p-4 lg:p-8">
			<p class="text-sm text-muted-foreground">
				Access is by invitation: people sign in with SSO only once invited here. A user is
				<em>pending</em> until their first login. Deactivate to block someone and keep the audit
				trail.
				{#if session.dev}<br />Development mode: you act as a built-in admin that isn't listed.{/if}
			</p>
			<div class="rounded-lg border">
				<Table.Root>
					<Table.Header>
						<Table.Row>
							<Table.Head>User</Table.Head>
							<Table.Head class="w-32">Role</Table.Head>
							<Table.Head class="w-40">Status</Table.Head>
							<Table.Head class="w-12"><span class="sr-only">Actions</span></Table.Head>
						</Table.Row>
					</Table.Header>
					<Table.Body>
						{#if !loaded}
							<Table.Row>
								<Table.Cell colspan={4} class="text-muted-foreground">Loading…</Table.Cell>
							</Table.Row>
						{:else if users.length === 0}
							<Table.Row>
								<Table.Cell colspan={4} class="text-muted-foreground">
									No users yet. Invite someone.
								</Table.Cell>
							</Table.Row>
						{/if}
						{#each users as u (u.id)}
							{@const me = u.id === session.me?.id}
							<Table.Row class={u.status === 'deactivated' ? 'opacity-60' : undefined}>
								<Table.Cell>
									<div class="truncate font-medium">
										{u.name || u.email}
										{#if me}<span class="text-xs font-normal text-muted-foreground">
												(you)
											</span>{/if}
									</div>
									{#if u.name}<div class="truncate text-xs text-muted-foreground">
											{u.email}
										</div>{/if}
								</Table.Cell>
								<Table.Cell>
									<Select.Root
										value={u.role}
										class="h-7"
										aria-label="Role of {u.email}"
										onchange={(e: Event) => {
											const role = (e.currentTarget as HTMLSelectElement).value as
												'admin' | 'member';
											void update(
												u,
												{ role },
												`${u.email} is now ${role === 'admin' ? 'an admin' : 'a member'}`
											);
										}}
									>
										<Select.Option value="member">Member</Select.Option>
										<Select.Option value="admin">Admin</Select.Option>
									</Select.Root>
								</Table.Cell>
								<Table.Cell>
									<Badge variant={statusVariant[u.status]}>{u.status}</Badge>
									{#if u.lastLoginAt}
										<div class="mt-0.5 text-xs text-muted-foreground" title="Last login">
											{shortDate(u.lastLoginAt)}
										</div>
									{/if}
								</Table.Cell>
								<Table.Cell>
									<DropdownMenu.Root>
										<DropdownMenu.Trigger>
											{#snippet child({ props })}
												<Button
													{...props}
													variant="ghost"
													size="icon-sm"
													aria-label="Actions for {u.email}"
												>
													<Ellipsis class="size-4" />
												</Button>
											{/snippet}
										</DropdownMenu.Trigger>
										<DropdownMenu.Content align="end">
											{#if u.status === 'deactivated'}
												<DropdownMenu.Item
													onclick={() => update(u, { active: true }, `Reactivated ${u.email}`)}
												>
													Reactivate
												</DropdownMenu.Item>
											{:else}
												<DropdownMenu.Item
													onclick={() =>
														update(
															u,
															{ active: false },
															`Deactivated ${u.email}: signed out everywhere`
														)}
												>
													Deactivate
												</DropdownMenu.Item>
											{/if}
											<DropdownMenu.Separator />
											<DropdownMenu.Item
												variant="destructive"
												onclick={() => {
													deleting = u;
													confirmOpen = true;
												}}
											>
												Delete…
											</DropdownMenu.Item>
										</DropdownMenu.Content>
									</DropdownMenu.Root>
								</Table.Cell>
							</Table.Row>
						{/each}
					</Table.Body>
				</Table.Root>
			</div>
		</div>
	{/if}
</div>

<ConfirmDialog
	bind:open={confirmOpen}
	title="Delete {deleting?.email ?? ''}?"
	description="Their inbox access and sessions are removed. This cannot be undone; deactivating keeps the record instead."
	action="Delete"
	onconfirm={remove}
/>
