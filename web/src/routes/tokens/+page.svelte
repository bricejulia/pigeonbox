<script lang="ts">
	import { toast } from 'svelte-sonner';
	import Trash from '@lucide/svelte/icons/trash-2';
	import { api } from '#lib/api/client.js';
	import { problem } from '#lib/api/errors.js';
	import type { Token } from '#lib/api/types.js';
	import { shortDate } from '#lib/format.js';
	import { inboxes } from '#lib/stores/inboxes.svelte.js';
	import { session } from '#lib/stores/session.svelte.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import ConfirmDialog from '#lib/components/app/confirm-dialog.svelte';
	import CreateTokenDialog from '#lib/components/app/create-token-dialog.svelte';

	let tokens = $state<Token[]>([]);
	let loaded = $state(false);
	let revoking = $state<Token | null>(null);
	let confirmOpen = $state(false);

	async function load() {
		const { data } = await api.GET('/api/v1/tokens');
		tokens = data?.tokens ?? [];
		loaded = true;
	}

	$effect(() => {
		if (!session.dev) void load();
	});

	async function revoke() {
		if (!revoking) return;
		const { error } = await api.DELETE('/api/v1/tokens/{id}', {
			params: { path: { id: revoking.id } }
		});
		if (error) toast.error(problem(error, 'Could not revoke'));
		else toast.success(`Revoked “${revoking.name}”`);
		revoking = null;
		await load();
	}

	const scope = (t: Token) =>
		(t.inboxIds ?? []).length === 0
			? 'All my inboxes'
			: (t.inboxIds ?? []).map((id) => inboxes.byId(id)?.name ?? 'deleted inbox').join(', ');
	const expired = (t: Token) => !!t.expiresAt && new Date(t.expiresAt) < new Date();
</script>

<svelte:head><title>API tokens · pigeonbox</title></svelte:head>

<div class="flex min-w-0 flex-1 flex-col overflow-y-auto">
	<header class="flex h-12 shrink-0 items-center gap-2 border-b px-4">
		<h1 class="font-semibold">API tokens</h1>
		{#if !session.dev}<div class="ml-auto"><CreateTokenDialog oncreated={load} /></div>{/if}
	</header>

	<div class="mx-auto w-full max-w-4xl space-y-4 p-4 lg:p-8">
		<p class="text-sm text-muted-foreground">
			Personal tokens let tests and scripts read caught mail through the
			<Button
				href="/api/docs"
				target="_blank"
				rel="noopener"
				variant="link"
				class="h-auto p-0 text-sm"
			>
				REST API
			</Button>
			with <code class="rounded bg-muted px-1">Authorization: Bearer pbx_…</code>. A token acts as
			you, can be limited to some inboxes and to reading, and never manages tokens itself.
		</p>
		{#if session.dev}
			<p class="rounded-lg border border-dashed p-4 text-sm text-muted-foreground">
				API tokens need SSO login. In development mode (<code>PIGEONBOX_AUTH=none</code>) the API is
				open without a token.
			</p>
		{:else}
			<div class="rounded-lg border">
				<Table.Root>
					<Table.Header>
						<Table.Row>
							<Table.Head>Name</Table.Head>
							<Table.Head>Access</Table.Head>
							<Table.Head class="w-28">Last used</Table.Head>
							<Table.Head class="w-28">Expires</Table.Head>
							<Table.Head class="w-12"><span class="sr-only">Actions</span></Table.Head>
						</Table.Row>
					</Table.Header>
					<Table.Body>
						{#if !loaded}
							<Table.Row>
								<Table.Cell colspan={5} class="text-muted-foreground">Loading…</Table.Cell>
							</Table.Row>
						{:else if tokens.length === 0}
							<Table.Row>
								<Table.Cell colspan={5} class="text-muted-foreground">No tokens yet.</Table.Cell>
							</Table.Row>
						{/if}
						{#each tokens as t (t.id)}
							<Table.Row class={expired(t) ? 'opacity-60' : undefined}>
								<Table.Cell class="font-medium">{t.name}</Table.Cell>
								<Table.Cell>
									<div class="flex flex-wrap items-center gap-1.5">
										<Badge variant={t.readOnly ? 'secondary' : 'outline'}>
											{t.readOnly ? 'read-only' : 'read & write'}
										</Badge>
										<span class="text-xs text-muted-foreground">{scope(t)}</span>
									</div>
								</Table.Cell>
								<Table.Cell class="text-xs text-muted-foreground">
									{t.lastUsedAt ? shortDate(t.lastUsedAt) : 'Never'}
								</Table.Cell>
								<Table.Cell class="text-xs text-muted-foreground">
									{#if !t.expiresAt}Never{:else if expired(t)}<Badge variant="destructive">
											expired
										</Badge>{:else}{shortDate(t.expiresAt)}{/if}
								</Table.Cell>
								<Table.Cell>
									<Button
										variant="ghost"
										size="icon-sm"
										aria-label="Revoke {t.name}"
										onclick={() => {
											revoking = t;
											confirmOpen = true;
										}}
									>
										<Trash class="size-4" />
									</Button>
								</Table.Cell>
							</Table.Row>
						{/each}
					</Table.Body>
				</Table.Root>
			</div>
		{/if}
	</div>
</div>

<ConfirmDialog
	bind:open={confirmOpen}
	title="Revoke “{revoking?.name ?? ''}”?"
	description="Scripts using this token get 401 immediately."
	action="Revoke"
	onconfirm={revoke}
/>
