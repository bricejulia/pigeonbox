<script lang="ts">
	import { live } from '#lib/stores/live.svelte.js';

	const label = $derived(
		{ live: 'Live', connecting: 'Connecting…', offline: 'Reconnecting…' }[live.status]
	);
</script>

<span
	class={[
		'flex items-center gap-1.5 text-xs',
		live.status === 'live' ? 'text-emerald-600 dark:text-emerald-400' : 'text-muted-foreground'
	]}
	title={live.status === 'live' ? 'New mail appears automatically' : 'Live updates paused'}
>
	<span class="relative flex size-1.5">
		{#if live.status === 'live'}
			<span class="absolute inline-flex size-full animate-ping rounded-full bg-current opacity-60"
			></span>
		{/if}
		<span class="relative inline-flex size-1.5 rounded-full bg-current"></span>
	</span>
	{label}
</span>
