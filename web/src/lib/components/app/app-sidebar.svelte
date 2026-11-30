<script lang="ts">
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import Bird from '@lucide/svelte/icons/bird';
	import InboxIcon from '@lucide/svelte/icons/inbox';
	import { inboxes } from '#lib/stores/inboxes.svelte.js';
	import ThemeToggle from '#lib/components/theme-toggle.svelte';
	import LiveIndicator from './live-indicator.svelte';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
</script>

<aside class="flex w-60 shrink-0 flex-col border-r bg-sidebar text-sidebar-foreground">
	<a href={resolve('/')} class="flex h-12 items-center gap-2 border-b px-4">
		<Bird class="size-5" />
		<span class="font-semibold tracking-tight">pigeonbox</span>
	</a>

	<div
		class="px-3 pt-4 pb-1 text-[11px] font-medium tracking-wider text-muted-foreground uppercase"
	>
		Inboxes
	</div>
	<nav class="flex-1 space-y-0.5 overflow-y-auto px-2" aria-label="Inboxes">
		{#if !inboxes.loaded}
			{#each [1, 2, 3] as i (i)}
				<Skeleton class="my-1 h-7 w-full" />
			{/each}
		{:else if inboxes.list.length === 0}
			<p class="px-2 py-1.5 text-xs text-muted-foreground">No inboxes yet.</p>
		{/if}
		{#each inboxes.list as inbox (inbox.id)}
			{@const active = page.params.inboxId === inbox.id}
			<a
				href={resolve('/inboxes/[inboxId]', { inboxId: inbox.id })}
				aria-current={active ? 'page' : undefined}
				class={[
					'flex items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-sidebar-accent',
					active && 'bg-sidebar-accent font-medium text-sidebar-accent-foreground'
				]}
			>
				<InboxIcon class="size-4 shrink-0 text-muted-foreground" />
				<span class="truncate">{inbox.name}</span>
				{#if inbox.unreadCount > 0}
					<span
						class="ml-auto rounded-full bg-primary px-1.5 text-[11px] leading-5 font-medium text-primary-foreground tabular-nums"
						aria-label="{inbox.unreadCount} unread"
					>
						{inbox.unreadCount > 999 ? '999+' : inbox.unreadCount}
					</span>
				{/if}
			</a>
		{/each}
	</nav>

	<div class="flex items-center justify-between border-t px-3 py-2">
		<LiveIndicator />
		<ThemeToggle />
	</div>
</aside>
