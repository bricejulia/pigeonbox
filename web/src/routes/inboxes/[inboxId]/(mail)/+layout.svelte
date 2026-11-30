<script lang="ts">
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import Search from '@lucide/svelte/icons/search';
	import Paperclip from '@lucide/svelte/icons/paperclip';
	import Trash from '@lucide/svelte/icons/trash-2';
	import Settings from '@lucide/svelte/icons/settings';
	import { api } from '#lib/api/client.js';
	import { inboxes } from '#lib/stores/inboxes.svelte.js';
	import { MessageList } from '#lib/stores/messages.svelte.js';
	import MessageRow from '#lib/components/app/message-row.svelte';
	import LiveIndicator from '#lib/components/app/live-indicator.svelte';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Toggle } from '#lib/components/ui/toggle/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	const inboxId = $derived(page.params.inboxId ?? '');
	const selectedId = $derived(page.params.messageId);
	const inbox = $derived(inboxes.byId(inboxId));
	const list = $derived(new MessageList(inboxId));

	let search = $state('');
	let debounced = $state('');
	let attachments = $state(false);
	let searchInput = $state<HTMLInputElement | null>(null);
	let listEl = $state<HTMLElement | null>(null);

	// Reset filters when switching inbox.
	$effect.pre(() => {
		void inboxId;
		search = debounced = '';
		attachments = false;
	});

	$effect(() => {
		const q = search.trim();
		const t = setTimeout(() => (debounced = q), 250);
		return () => clearTimeout(t);
	});

	$effect(() => {
		void list.reload({ search: debounced, attachments });
	});

	$effect(() => list.follow());

	function open(id: string) {
		void goto(resolve('/inboxes/[inboxId]/(mail)/[messageId]', { inboxId, messageId: id }), {
			reset: false
		});
	}

	// Keep the selected row visible (keyboard navigation, live inserts).
	$effect(() => {
		if (!selectedId || !listEl) return;
		listEl
			.querySelector(`[data-message-id="${CSS.escape(selectedId)}"]`)
			?.scrollIntoView({ block: 'nearest' });
	});

	function onkeydown(e: KeyboardEvent) {
		const target = e.target as HTMLElement;
		if (e.metaKey || e.ctrlKey || e.altKey) return;
		if (target.closest('input, textarea, select, [contenteditable]')) {
			if (e.key === 'Escape') target.blur();
			return;
		}
		if (e.key === '/') {
			e.preventDefault();
			searchInput?.focus();
			return;
		}
		if (e.key === 'Escape' && selectedId) {
			void goto(resolve('/inboxes/[inboxId]/(mail)', { inboxId }));
			return;
		}
		const step = { j: 1, ArrowDown: 1, k: -1, ArrowUp: -1 }[e.key];
		if (!step || list.items.length === 0) return;
		e.preventDefault();
		const i = list.items.findIndex((m) => m.id === selectedId);
		const next = i < 0 ? 0 : Math.min(Math.max(i + step, 0), list.items.length - 1);
		open(list.items[next].id);
		if (next >= list.items.length - 5) void list.more();
	}

	/** Loads the next page when the sentinel scrolls into view. */
	function infinite(node: HTMLElement) {
		const io = new IntersectionObserver((entries) => {
			if (entries.some((en) => en.isIntersecting)) void list.more();
		});
		io.observe(node);
		return () => io.disconnect();
	}

	async function clearInbox() {
		if (!inbox || !confirm(`Delete every message in “${inbox.name}”?`)) return;
		await api.DELETE('/api/v1/inboxes/{inboxId}/messages', { params: { path: { inboxId } } });
		if (selectedId) void goto(resolve('/inboxes/[inboxId]/(mail)', { inboxId }));
	}
</script>

<svelte:window {onkeydown} />
<svelte:head>
	<title
		>{inbox
			? `${inbox.unreadCount ? `(${inbox.unreadCount}) ` : ''}${inbox.name} · pigeonbox`
			: 'pigeonbox'}</title
	>
</svelte:head>

<section
	class={['flex w-full shrink-0 flex-col border-r lg:w-[380px]', selectedId && 'max-lg:hidden']}
	aria-label="Messages"
>
	<header class="flex h-12 items-center gap-3 border-b px-4">
		<h1 class="truncate font-semibold">{inbox?.name ?? ''}</h1>
		<LiveIndicator />
		{#if inbox?.role === 'manager'}
			<Button
				href={resolve('/inboxes/[inboxId]/settings', { inboxId })}
				variant="ghost"
				size="icon-sm"
				class="ml-auto text-muted-foreground"
				aria-label="Inbox settings"
				title="Inbox settings"
			>
				<Settings class="size-4" />
			</Button>
		{/if}
		<Button
			variant="ghost"
			size="icon-sm"
			class={['text-muted-foreground', inbox?.role !== 'manager' && 'ml-auto']}
			onclick={clearInbox}
			disabled={list.items.length === 0}
			aria-label="Delete all messages"
			title="Delete all messages"
		>
			<Trash class="size-4" />
		</Button>
	</header>

	<div class="flex items-center gap-2 border-b px-3 py-2">
		<div class="relative flex-1">
			<Search class="absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
			<Input
				bind:ref={searchInput}
				bind:value={search}
				type="search"
				placeholder="Search subject, from, to…  /"
				class="h-8 pl-8"
				aria-label="Search messages"
			/>
		</div>
		<Toggle
			bind:pressed={attachments}
			size="sm"
			variant="outline"
			aria-label="Only messages with attachments"
			title="Only messages with attachments"
		>
			<Paperclip class="size-3.5" />
		</Toggle>
	</div>

	<div bind:this={listEl} class="flex-1 overflow-y-auto">
		{#if !list.loaded}
			{#each [1, 2, 3, 4, 5] as i (i)}
				<div class="space-y-1.5 border-b px-4 py-3">
					<Skeleton class="h-3.5 w-1/2" />
					<Skeleton class="h-3.5 w-3/4" />
				</div>
			{/each}
		{:else if list.error}
			<p class="p-6 text-center text-destructive">{list.error}</p>
		{:else if list.items.length === 0}
			<div class="p-8 text-center text-muted-foreground">
				{#if list.filtered}
					No messages match.
				{:else}
					<p class="font-medium text-foreground">No messages yet</p>
					<p class="mt-1 text-xs">
						Mail sent with this inbox's SMTP credentials appears here live.
					</p>
					{#if inbox?.role === 'manager'}
						<Button
							href={resolve('/inboxes/[inboxId]/settings', { inboxId })}
							variant="outline"
							size="sm"
							class="mt-4"
						>
							<Settings class="size-4" /> SMTP settings & snippets
						</Button>
					{/if}
				{/if}
			</div>
		{:else}
			{#each list.items as message (message.id)}
				<MessageRow {message} selected={message.id === selectedId} />
			{/each}
			{#if list.hasMore}
				<div {@attach infinite} class="p-3 text-center text-xs text-muted-foreground">Loading…</div>
			{/if}
		{/if}
	</div>
</section>

<div class={['min-w-0 flex-1', !selectedId && 'max-lg:hidden']}>
	{@render children()}
</div>
