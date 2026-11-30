<script lang="ts">
	import Copy from '@lucide/svelte/icons/copy';
	import Check from '@lucide/svelte/icons/check';
	import { Button } from '#lib/components/ui/button/index.js';

	/** Fetches url as text and shows it preformatted, optionally with a copy button. */
	let {
		url,
		copy = false,
		limit = 512 * 1024
	}: { url: string; copy?: boolean; limit?: number } = $props();

	let text = $state<string | null>(null);
	let error = $state<string | null>(null);
	let copied = $state(false);

	$effect(() => {
		const u = url;
		text = error = null;
		const ctl = new AbortController();
		fetch(u, { signal: ctl.signal })
			.then(async (r) => {
				if (!r.ok) throw new Error(`HTTP ${r.status}`);
				text = await r.text();
			})
			.catch((e: unknown) => {
				if (!ctl.signal.aborted) error = e instanceof Error ? e.message : String(e);
			});
		return () => ctl.abort();
	});

	const shown = $derived(text && text.length > limit ? text.slice(0, limit) : text);

	async function doCopy() {
		if (text === null) return;
		await navigator.clipboard.writeText(text);
		copied = true;
		setTimeout(() => (copied = false), 1500);
	}
</script>

<div class="relative h-full overflow-auto">
	{#if copy && text !== null}
		<Button variant="outline" size="sm" class="absolute top-3 right-3" onclick={doCopy}>
			{#if copied}<Check class="size-3.5" /> Copied{:else}<Copy class="size-3.5" /> Copy{/if}
		</Button>
	{/if}
	{#if error}
		<p class="p-4 text-destructive">Could not load: {error}</p>
	{:else if shown === null}
		<p class="p-4 text-muted-foreground">Loading…</p>
	{:else}
		<pre class="p-4 font-mono text-xs leading-relaxed break-words whitespace-pre-wrap">{shown}</pre>
		{#if text && text.length > limit}
			<p class="px-4 pb-4 text-xs text-muted-foreground">
				Truncated at {Math.round(limit / 1024)} KB — download the .eml for the full source.
			</p>
		{/if}
	{/if}
</div>
