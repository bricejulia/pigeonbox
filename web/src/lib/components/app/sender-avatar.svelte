<script lang="ts">
	import type { Address } from '#lib/api/types.js';

	let { address, class: className = 'size-9 text-sm' }: { address?: Address; class?: string } =
		$props();

	const label = $derived(address?.name || address?.address || '?');
	const initials = $derived(
		label
			.replace(/@.*/, '')
			.split(/[\s._-]+/)
			.filter(Boolean)
			.slice(0, 2)
			.map((w) => w[0]?.toUpperCase())
			.join('') || '?'
	);
	// Stable color per address.
	const hue = $derived(
		[...(address?.address ?? label)].reduce((h, c) => (h * 31 + c.charCodeAt(0)) % 360, 7)
	);
</script>

<span
	class={[
		'grid shrink-0 place-items-center rounded-full font-semibold text-white select-none',
		className
	]}
	style:background-color="oklch(0.6 0.15 {hue})"
	aria-hidden="true"
>
	{initials}
</span>
