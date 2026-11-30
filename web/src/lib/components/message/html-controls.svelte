<script lang="ts">
	import ImageOff from '@lucide/svelte/icons/image-off';
	import ImageIcon from '@lucide/svelte/icons/image';
	import Monitor from '@lucide/svelte/icons/monitor';
	import Tablet from '@lucide/svelte/icons/tablet';
	import Smartphone from '@lucide/svelte/icons/smartphone';
	import * as ToggleGroup from '#lib/components/ui/toggle-group/index.js';
	import { Button } from '#lib/components/ui/button/index.js';

	type Width = 'desktop' | 'tablet' | 'mobile';
	let { images = $bindable(), width = $bindable() }: { images: boolean; width: Width } = $props();
</script>

<Button
	variant="ghost"
	size="xs"
	class={images ? 'text-muted-foreground' : 'text-amber-700 dark:text-amber-400'}
	onclick={() => (images = !images)}
	title="Remote images are blocked by default: they can track that the mail was opened"
>
	{#if images}<ImageIcon class="size-3.5" /> Hide remote images{:else}<ImageOff class="size-3.5" /> Remote
		images blocked · Load{/if}
</Button>
<ToggleGroup.Root
	type="single"
	size="sm"
	variant="outline"
	class="max-md:hidden"
	value={width}
	onValueChange={(v: string) => {
		if (v === 'desktop' || v === 'tablet' || v === 'mobile') width = v;
	}}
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
