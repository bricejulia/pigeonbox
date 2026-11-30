<script lang="ts">
	import './layout.css';
	import favicon from '#lib/assets/favicon.svg';
	import { ModeWatcher } from 'mode-watcher';
	import { Toaster } from '#lib/components/ui/sonner/index.js';
	import AppSidebar from '#lib/components/app/app-sidebar.svelte';
	import LoginScreen from '#lib/components/app/login-screen.svelte';
	import DevBanner from '#lib/components/app/dev-banner.svelte';
	import { inboxes } from '#lib/stores/inboxes.svelte.js';
	import { session } from '#lib/stores/session.svelte.js';
	import type { LayoutProps } from './$types';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';

	let { children }: LayoutProps = $props();

	void session.load();

	// Leave an inbox that was deleted (or whose access was revoked).
	$effect(() => {
		const id = page.params.inboxId;
		if (id && inboxes.loaded && !inboxes.byId(id)) void goto(resolve('/'), { replace: true });
	});

	// Inboxes and the live stream need a session.
	$effect(() => {
		if (session.status === 'authenticated') inboxes.start();
	});
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
	<title>pigeonbox</title>
</svelte:head>

<ModeWatcher />
<Toaster richColors position="bottom-right" />
{#if session.status === 'anonymous'}
	<LoginScreen />
{:else if session.status === 'error'}
	<p class="p-8 text-center text-destructive">pigeonbox is unreachable. Retry in a moment.</p>
{:else if session.status === 'authenticated'}
	<div class="flex h-svh flex-col overflow-hidden text-sm">
		{#if session.dev}<DevBanner />{/if}
		<div class="flex min-h-0 flex-1">
			<AppSidebar />
			<main class="flex min-w-0 flex-1">
				{@render children()}
			</main>
		</div>
	</div>
{/if}
