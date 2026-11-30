<script lang="ts">
	import MailOpen from '@lucide/svelte/icons/mail-open';
</script>

<div class="flex h-full flex-col items-center justify-center gap-2 text-muted-foreground">
	<MailOpen class="size-8" />
	<p>Select a message</p>
	<p class="text-xs">
		<kbd class="rounded border px-1">j</kbd> / <kbd class="rounded border px-1">k</kbd> to navigate,
		<kbd class="rounded border px-1">/</kbd> to search
	</p>
</div>
