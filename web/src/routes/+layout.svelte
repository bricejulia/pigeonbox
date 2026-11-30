<script lang="ts">
	import './layout.css';
	import favicon from '#lib/assets/favicon.svg';
	import { ModeWatcher } from 'mode-watcher';
	import AppSidebar from '#lib/components/app/app-sidebar.svelte';
	import { inboxes } from '#lib/stores/inboxes.svelte.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	inboxes.start();
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
	<title>pigeonbox</title>
</svelte:head>

<ModeWatcher />
<div class="flex h-svh overflow-hidden text-sm">
	<AppSidebar />
	<main class="flex min-w-0 flex-1">
		{@render children()}
	</main>
</div>
