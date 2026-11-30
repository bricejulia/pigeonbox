<script lang="ts">
	import ImageIcon from '@lucide/svelte/icons/image';
	import Monitor from '@lucide/svelte/icons/monitor';
	import Tablet from '@lucide/svelte/icons/tablet';
	import Smartphone from '@lucide/svelte/icons/smartphone';
	import * as ToggleGroup from '#lib/components/ui/toggle-group/index.js';
	import { Toggle } from '#lib/components/ui/toggle/index.js';

	let { id }: { id: string } = $props();

	let images = $state(false);
	let width = $state<'desktop' | 'tablet' | 'mobile'>('desktop');
	const widths = { desktop: '100%', tablet: '768px', mobile: '375px' };

	// New message: back to the safe defaults.
	$effect.pre(() => {
		void id;
		images = false;
	});

	function setWidth(v: string) {
		if (v in widths) width = v as keyof typeof widths;
	}

	const src = $derived(
		`/api/v1/messages/${encodeURIComponent(id)}/html${images ? '?images=true' : ''}`
	);
</script>

<div class="flex h-full flex-col">
	<div class="flex items-center gap-2 border-b px-4 py-1.5">
		<Toggle
			bind:pressed={images}
			size="sm"
			variant="outline"
			title="Remote images are blocked by default (tracking pixels)"
		>
			<ImageIcon class="size-3.5" />
			{images ? 'Remote images on' : 'Load remote images'}
		</Toggle>
		<ToggleGroup.Root
			type="single"
			size="sm"
			variant="outline"
			class="ml-auto max-md:hidden"
			value={width}
			onValueChange={setWidth}
			aria-label="Preview width"
		>
			<ToggleGroup.Item value="desktop" aria-label="Desktop width" title="Desktop">
				<Monitor class="size-3.5" />
			</ToggleGroup.Item>
			<ToggleGroup.Item value="tablet" aria-label="Tablet width (768px)" title="Tablet · 768px">
				<Tablet class="size-3.5" />
			</ToggleGroup.Item>
			<ToggleGroup.Item value="mobile" aria-label="Mobile width (375px)" title="Mobile · 375px">
				<Smartphone class="size-3.5" />
			</ToggleGroup.Item>
		</ToggleGroup.Root>
	</div>
	<div class="flex flex-1 justify-center overflow-hidden bg-muted/40">
		<!--
			Untrusted HTML: sandboxed without allow-scripts / allow-same-origin.
			The server's CSP enforces the same even if this attribute were removed.
		-->
		<iframe
			title="HTML body"
			{src}
			sandbox="allow-popups allow-popups-to-escape-sandbox"
			referrerpolicy="no-referrer"
			class="h-full border-x bg-white transition-[width] duration-200"
			style:width={widths[width]}
		></iframe>
	</div>
</div>
