<script lang="ts">
	import { widths, type PreviewWidth } from './preview.js';

	let { id, images, width }: { id: string; images: boolean; width: PreviewWidth } = $props();

	const src = $derived(
		`/api/v1/messages/${encodeURIComponent(id)}/html${images ? '?images=true' : ''}`
	);
</script>

<div class="flex h-full justify-center overflow-hidden bg-muted/40">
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
