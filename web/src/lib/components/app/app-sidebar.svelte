<script lang="ts">
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import Bird from '@lucide/svelte/icons/bird';
	import InboxIcon from '@lucide/svelte/icons/inbox';
	import { inboxes } from '#lib/stores/inboxes.svelte.js';
	import ThemeToggle from '#lib/components/theme-toggle.svelte';
	import UserMenu from './user-menu.svelte';
	import UsersIcon from '@lucide/svelte/icons/users';
	import SettingsIcon from '@lucide/svelte/icons/settings';
	import KeyRound from '@lucide/svelte/icons/key-round';
	import CreateInboxDialog from './create-inbox-dialog.svelte';
	import { session } from '#lib/stores/session.svelte.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
</script>

<!-- Icon rail below md, full sidebar from md. -->
<aside class="flex w-14 shrink-0 flex-col border-r bg-sidebar text-sidebar-foreground md:w-60">
	<a
		href={resolve('/')}
		class="flex h-12 items-center gap-2 border-b px-4 max-md:justify-center max-md:px-0"
		aria-label="pigeonbox"
	>
		<Bird class="size-5 shrink-0" />
		<span class="font-semibold tracking-tight max-md:hidden">pigeonbox</span>
	</a>

	<div class="flex items-center justify-between px-3 pt-4 pb-1 max-md:justify-center max-md:px-0">
		<span
			class="text-[11px] font-medium tracking-wider text-muted-foreground uppercase max-md:sr-only"
		>
			Inboxes
		</span>
		{#if session.isAdmin}<CreateInboxDialog />{/if}
	</div>
	<nav class="flex-1 space-y-0.5 overflow-y-auto px-2" aria-label="Inboxes">
		{#if !inboxes.loaded}
			{#each [1, 2, 3] as i (i)}
				<Skeleton class="my-1 h-7 w-full" />
			{/each}
		{:else if inboxes.list.length === 0}
			<p class="px-2 py-1.5 text-xs text-muted-foreground max-md:hidden">No inboxes yet.</p>
		{/if}
		{#each inboxes.list as inbox (inbox.id)}
			{@const active = page.params.inboxId === inbox.id}
			<a
				href={resolve('/inboxes/[inboxId]/(mail)', { inboxId: inbox.id })}
				aria-current={active ? 'page' : undefined}
				aria-label="{inbox.name}{inbox.unreadCount ? `, ${inbox.unreadCount} unread` : ''}"
				title={inbox.name}
				class={[
					'relative flex items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-sidebar-accent max-md:justify-center',
					active && 'bg-sidebar-accent font-medium text-sidebar-accent-foreground'
				]}
			>
				<InboxIcon class="size-4 shrink-0 text-muted-foreground max-md:hidden" />
				<span
					class="grid size-7 place-items-center rounded-md bg-muted text-xs font-semibold uppercase md:hidden"
					aria-hidden="true"
				>
					{inbox.name.slice(0, 2)}
				</span>
				<span class="truncate max-md:hidden">{inbox.name}</span>
				{#if inbox.unreadCount > 0}
					<span
						class="ml-auto rounded-full bg-primary px-1.5 text-[11px] leading-5 font-medium text-primary-foreground tabular-nums max-md:absolute max-md:top-0 max-md:right-0 max-md:px-1 max-md:text-[10px] max-md:leading-4"
						aria-hidden="true"
					>
						{inbox.unreadCount > 999 ? '999+' : inbox.unreadCount}
					</span>
				{/if}
			</a>
		{/each}
	</nav>

	<nav class="space-y-0.5 px-2 pb-2" aria-label="Account">
		<a
			href={resolve('/tokens')}
			aria-current={page.route.id === '/tokens' ? 'page' : undefined}
			title="API tokens"
			class={[
				'flex items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-sidebar-accent max-md:justify-center',
				page.route.id === '/tokens' &&
					'bg-sidebar-accent font-medium text-sidebar-accent-foreground'
			]}
		>
			<KeyRound class="size-4 shrink-0 text-muted-foreground" />
			<span class="max-md:hidden">API tokens</span>
		</a>
	</nav>

	{#if session.isAdmin}
		<div
			class="px-3 pt-2 pb-1 text-[11px] font-medium tracking-wider text-muted-foreground uppercase max-md:sr-only"
		>
			Admin
		</div>
		<nav class="space-y-0.5 px-2 pb-2" aria-label="Admin">
			<a
				href={resolve('/users')}
				aria-current={page.route.id === '/users' ? 'page' : undefined}
				title="Users"
				class={[
					'flex items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-sidebar-accent max-md:justify-center',
					page.route.id === '/users' &&
						'bg-sidebar-accent font-medium text-sidebar-accent-foreground'
				]}
			>
				<UsersIcon class="size-4 shrink-0 text-muted-foreground" />
				<span class="max-md:hidden">Users</span>
			</a>
			<a
				href={resolve('/settings')}
				aria-current={page.route.id === '/settings' ? 'page' : undefined}
				title="Settings"
				class={[
					'flex items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-sidebar-accent max-md:justify-center',
					page.route.id === '/settings' &&
						'bg-sidebar-accent font-medium text-sidebar-accent-foreground'
				]}
			>
				<SettingsIcon class="size-4 shrink-0 text-muted-foreground" />
				<span class="max-md:hidden">Settings</span>
			</a>
		</nav>
	{/if}

	<div class="flex items-center gap-1 border-t p-2 max-md:flex-col">
		<UserMenu />
		<ThemeToggle />
	</div>
</aside>
