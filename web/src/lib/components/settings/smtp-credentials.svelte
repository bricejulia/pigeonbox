<script lang="ts">
	import { toast } from 'svelte-sonner';
	import Eye from '@lucide/svelte/icons/eye';
	import EyeOff from '@lucide/svelte/icons/eye-off';
	import RefreshCw from '@lucide/svelte/icons/refresh-cw';
	import { api } from '#lib/api/client.js';
	import { problem } from '#lib/api/errors.js';
	import type { SMTPSettings } from '#lib/api/types.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import ConfirmDialog from '#lib/components/app/confirm-dialog.svelte';
	import CopyButton from './copy-button.svelte';
	import { snippets } from './snippets.js';

	let { inboxId }: { inboxId: string } = $props();

	let smtp = $state<SMTPSettings | null>(null);
	let reveal = $state(false);
	let confirmOpen = $state(false);

	$effect(() => {
		const id = inboxId;
		smtp = null;
		reveal = false;
		void api
			.GET('/api/v1/inboxes/{inboxId}/smtp', { params: { path: { inboxId: id } } })
			.then((r) => {
				if (id === inboxId) smtp = r.data ?? null;
			});
	});

	async function rotate() {
		const { data, error } = await api.POST('/api/v1/inboxes/{inboxId}/smtp/rotate', {
			params: { path: { inboxId } }
		});
		if (error || !data) {
			toast.error(problem(error, 'Could not rotate the password'));
			return;
		}
		smtp = data;
		reveal = true;
		toast.success('New password generated. Update your apps.');
	}

	const rows = $derived(
		smtp
			? [
					{ label: 'Host', value: smtp.host },
					{ label: 'Port', value: String(smtp.port) },
					{ label: 'Username', value: smtp.username },
					{ label: 'Password', value: smtp.password, secret: true }
				]
			: []
	);
	// Snippets mask the password like the field above; copying uses the real one.
	const real = $derived(smtp ? snippets(smtp) : []);
	const shown = $derived(
		smtp ? (reveal ? real : snippets({ ...smtp, password: '•'.repeat(16) })) : []
	);
	const tls = $derived(
		!smtp
			? ''
			: smtp.requireTls
				? 'STARTTLS required'
				: smtp.startTls
					? 'STARTTLS available'
					: 'No TLS'
	);
</script>

<section class="space-y-4" aria-labelledby="smtp-title">
	<div class="flex items-start justify-between gap-4">
		<div>
			<h2 id="smtp-title" class="text-base font-semibold">SMTP credentials</h2>
			<p class="text-sm text-muted-foreground">
				Configure your app with these settings: every mail it sends lands in this inbox.
			</p>
		</div>
		<Button variant="outline" size="sm" onclick={() => (confirmOpen = true)} disabled={!smtp}>
			<RefreshCw class="size-4" /> Rotate password
		</Button>
	</div>

	{#if !smtp}
		<p class="text-sm text-muted-foreground">Loading…</p>
	{:else}
		<dl class="divide-y rounded-lg border text-sm">
			{#each rows as row (row.label)}
				<div class="flex items-center gap-3 px-3 py-2">
					<dt class="w-24 shrink-0 text-muted-foreground">{row.label}</dt>
					<dd class="min-w-0 flex-1 truncate font-mono text-[13px]">
						{row.secret && !reveal ? '•'.repeat(16) : row.value}
					</dd>
					{#if row.secret}
						<Button
							variant="ghost"
							size="icon-xs"
							onclick={() => (reveal = !reveal)}
							aria-label={reveal ? 'Hide password' : 'Show password'}
						>
							{#if reveal}<EyeOff class="size-3.5" />{:else}<Eye class="size-3.5" />{/if}
						</Button>
					{/if}
					<CopyButton value={row.value} label="Copy {row.label.toLowerCase()}" />
				</div>
			{/each}
			<div class="flex gap-3 px-3 py-2 text-muted-foreground">
				<dt class="w-24 shrink-0">Security</dt>
				<dd>
					{tls}{#if smtp.acceptsUnauthenticated}
						· also receives mail sent without login (default inbox){/if}
				</dd>
			</div>
		</dl>

		<Tabs.Root value="env">
			<Tabs.List>
				{#each real as s (s.id)}
					<Tabs.Trigger value={s.id}>{s.label}</Tabs.Trigger>
				{/each}
			</Tabs.List>
			{#each real as s, i (s.id)}
				<Tabs.Content value={s.id}>
					<div class="relative rounded-lg border bg-muted/40">
						<div
							class="flex items-center justify-between border-b px-3 py-1 text-xs text-muted-foreground"
						>
							<span>{s.file}</span>
							<CopyButton value={s.code} label="Copy {s.label} snippet" />
						</div>
						<pre class="overflow-x-auto p-3 font-mono text-xs leading-relaxed">{shown[i].code}</pre>
					</div>
				</Tabs.Content>
			{/each}
		</Tabs.Root>
	{/if}
</section>

<ConfirmDialog
	bind:open={confirmOpen}
	title="Rotate the SMTP password?"
	description="The current password stops working immediately. Apps using it will fail to send until you update them. The username stays the same."
	action="Rotate"
	onconfirm={rotate}
/>
