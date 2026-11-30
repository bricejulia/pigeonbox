<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import { mode, setMode } from 'mode-watcher';
	import Moon from '@lucide/svelte/icons/moon';
	import Sun from '@lucide/svelte/icons/sun';

	// toggleMode() flips the stored preference, which is "system" at first:
	// the first click could keep the same theme. Flip what is displayed.
	const toggle = () => setMode(mode.current === 'dark' ? 'light' : 'dark');
</script>

<Button variant="ghost" size="icon-sm" onclick={toggle} aria-label="Toggle theme">
	<Sun class="size-4 scale-100 rotate-0 transition-all dark:scale-0 dark:-rotate-90" />
	<Moon class="absolute size-4 scale-0 rotate-90 transition-all dark:scale-100 dark:rotate-0" />
</Button>
