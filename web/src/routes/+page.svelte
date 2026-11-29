<script lang="ts">
	import { api } from '#lib/api/client.js';
	import ThemeToggle from '#lib/components/theme-toggle.svelte';

	const version = api.GET('/api/v1/version').then(({ data }) => data?.version ?? 'unknown');
</script>

<div class="flex min-h-svh flex-col">
	<header class="flex h-12 items-center justify-between border-b px-4">
		<span class="font-semibold tracking-tight">pigeonbox</span>
		<ThemeToggle />
	</header>
	<main class="flex flex-1 flex-col items-center justify-center gap-2 text-center">
		<h1 class="text-2xl font-semibold">No inboxes yet</h1>
		<p class="text-sm text-muted-foreground">
			pigeonbox is under construction. Server version:
			{#await version then v}<code>{v}</code>{/await}
		</p>
	</main>
</div>
