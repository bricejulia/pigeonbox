<script lang="ts">
	import { page } from '$app/state';
	import Bird from '@lucide/svelte/icons/bird';
	import LogIn from '@lucide/svelte/icons/log-in';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import { Button } from '#lib/components/ui/button/index.js';
	import { session } from '#lib/stores/session.svelte.js';

	const messages: Record<string, string> = {
		not_invited: 'Your account has not been invited to pigeonbox. Ask an admin to add your email.',
		deactivated: 'Your account has been deactivated. Ask an admin.',
		email_unverified: 'Your identity provider did not confirm your email address.',
		identity_mismatch:
			'This email is already linked to another account at the identity provider. Ask an admin.',
		expired: 'The login took too long or was started elsewhere. Please try again.',
		provider_error: 'The identity provider cancelled the login.',
		provider_unavailable: 'The identity provider is unreachable. Try again in a moment.',
		failed: 'Login failed. Please try again.'
	};
	const code = $derived(page.url.searchParams.get('login_error'));
	const error = $derived(code ? (messages[code] ?? messages.failed) : null);
</script>

<div class="flex min-h-svh items-center justify-center bg-muted/40 p-4">
	<div class="w-full max-w-sm space-y-6 rounded-xl border bg-background p-8 shadow-sm">
		<div class="flex flex-col items-center gap-2 text-center">
			<Bird class="size-9" />
			<h1 class="text-xl font-semibold tracking-tight">pigeonbox</h1>
			<p class="text-sm text-muted-foreground">Email sandbox for your team</p>
		</div>
		{#if error}
			<p
				class="flex gap-2 rounded-md border border-amber-500/30 bg-amber-500/10 p-3 text-sm text-amber-700 dark:text-amber-300"
				role="alert"
			>
				<TriangleAlert class="mt-0.5 size-4 shrink-0" />
				{error}
			</p>
		{/if}
		<Button class="w-full" onclick={() => session.login()}>
			<LogIn class="size-4" /> Sign in with SSO
		</Button>
		<p class="text-center text-xs text-muted-foreground">Access is by invitation only.</p>
	</div>
</div>
