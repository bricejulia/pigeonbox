<script lang="ts">
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import ArrowLeft from '@lucide/svelte/icons/arrow-left';
	import Download from '@lucide/svelte/icons/download';
	import Mail from '@lucide/svelte/icons/mail';
	import Paperclip from '@lucide/svelte/icons/paperclip';
	import Trash from '@lucide/svelte/icons/trash-2';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import { api } from '#lib/api/client.js';
	import type { Address, MessageDetail } from '#lib/api/types.js';
	import { formatAddress, formatBytes, longDate } from '#lib/format.js';
	import { live } from '#lib/stores/live.svelte.js';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import HtmlPreview from '#lib/components/message/html-preview.svelte';
	import type { PreviewWidth } from '#lib/components/message/preview.js';
	import HtmlControls from '#lib/components/message/html-controls.svelte';
	import TextBlock from '#lib/components/message/text-block.svelte';
	import SenderAvatar from '#lib/components/app/sender-avatar.svelte';

	const inboxId = $derived(page.params.inboxId ?? '');
	const id = $derived(page.params.messageId ?? '');
	const base = $derived(`/api/v1/messages/${encodeURIComponent(id)}`);

	let message = $state<MessageDetail | null>(null);
	let notFound = $state(false);
	let tab = $state('html');
	// Safe defaults for every message: remote images blocked.
	let images = $state(false);
	let width = $state<PreviewWidth>('desktop');

	$effect(() => {
		const current = id;
		message = null;
		images = false;
		notFound = false;
		// Opening marks the message read (server side, shared state).
		void api.GET('/api/v1/messages/{id}', { params: { path: { id: current } } }).then((r) => {
			if (current !== id) return;
			if (!r.data) {
				notFound = true;
				return;
			}
			message = r.data;
			tab = r.data.hasHtml ? 'html' : 'text';
		});
	});

	// Leave the view when someone else deletes this message.
	$effect(() =>
		live.subscribe((name, data) => {
			const gone =
				(name === 'message.deleted' && (data as { id: string }).id === id) ||
				(name === 'inbox.cleared' && (data as { inboxId: string }).inboxId === inboxId);
			if (gone) void goto(resolve('/inboxes/[inboxId]/(mail)', { inboxId }));
		})
	);

	const back = $derived(resolve('/inboxes/[inboxId]/(mail)', { inboxId }));

	async function markUnread() {
		await api.PUT('/api/v1/messages/{id}/read', {
			params: { path: { id } },
			body: { isRead: false }
		});
		void goto(back);
	}

	async function remove() {
		await api.DELETE('/api/v1/messages/{id}', { params: { path: { id } } });
		void goto(back);
	}

	const files = $derived((message?.attachments ?? []).filter((a) => !a.inline || a.filename));
</script>

{#snippet addresses(label: string, list: Address[] | null)}
	{#if list?.length}
		<div class="flex gap-2">
			<dt class="w-10 shrink-0 text-muted-foreground">{label}</dt>
			<dd class="min-w-0 break-words">{list.map(formatAddress).join(', ')}</dd>
		</div>
	{/if}
{/snippet}

<svelte:head>
	{#if message}<title>{message.subject || '(no subject)'} · pigeonbox</title>{/if}
</svelte:head>

{#if notFound}
	<div class="flex h-full flex-col items-center justify-center gap-2 text-muted-foreground">
		<p>Message not found — it may have been deleted.</p>
		<a href={back} class="text-foreground underline">Back to inbox</a>
	</div>
{:else if !message}
	<div class="space-y-3 p-6">
		<Skeleton class="h-6 w-2/3" />
		<Skeleton class="h-4 w-1/2" />
		<Skeleton class="h-4 w-1/3" />
	</div>
{:else}
	<article class="flex h-full flex-col">
		<header class="space-y-3 border-b px-4 py-3 lg:px-6">
			<div class="flex items-start gap-2">
				<Button href={back} variant="ghost" size="icon-sm" class="lg:hidden" aria-label="Back">
					<ArrowLeft class="size-4" />
				</Button>
				<h2 class="min-w-0 flex-1 text-lg leading-snug font-semibold break-words">
					{message.subject || '(no subject)'}
				</h2>
				<div class="flex shrink-0 items-center">
					<Button
						variant="ghost"
						size="icon-sm"
						onclick={markUnread}
						title="Mark unread"
						aria-label="Mark unread"
					>
						<Mail class="size-4" />
					</Button>
					<Button
						variant="ghost"
						size="icon-sm"
						href="{base}/raw"
						download
						title="Download .eml"
						aria-label="Download .eml"
						data-sveltekit-reload
					>
						<Download class="size-4" />
					</Button>
					<Button
						variant="ghost"
						size="icon-sm"
						onclick={remove}
						title="Delete"
						aria-label="Delete message"
					>
						<Trash class="size-4" />
					</Button>
				</div>
			</div>
			<div class="flex items-start gap-3">
				<SenderAvatar address={message.from?.[0]} />
				<div class="min-w-0 flex-1">
					<div class="flex flex-wrap items-baseline gap-x-2">
						<span class="font-semibold">
							{message.from?.[0]?.name || message.from?.[0]?.address || '(unknown sender)'}
						</span>
						{#if message.from?.[0]?.name}
							<span class="truncate text-[13px] text-muted-foreground">
								{message.from[0].address}
							</span>
						{/if}
						<time
							class="ml-auto shrink-0 text-xs text-muted-foreground"
							datetime={message.receivedAt}
							title={longDate(message.receivedAt)}
						>
							{longDate(message.receivedAt)}
						</time>
					</div>
					<dl class="mt-1 space-y-0.5 text-[13px]">
						{@render addresses('To', message.to)}
						{@render addresses('Cc', message.cc)}
						{@render addresses('Bcc', message.bcc)}
						<div class="flex gap-2 text-muted-foreground">
							<dt class="w-10 shrink-0">Size</dt>
							<dd>{formatBytes(message.size)}</dd>
						</div>
					</dl>
				</div>
			</div>
			{#if files.length}
				<ul class="flex flex-wrap gap-2" aria-label="Attachments">
					{#each files as file (file.id)}
						<li>
							<Button
								variant="outline"
								size="xs"
								href="{base}/attachments/{encodeURIComponent(file.id)}"
								download={file.filename || true}
								data-sveltekit-reload
								class="font-normal"
							>
								<Paperclip class="size-3.5 text-muted-foreground" />
								<span class="max-w-48 truncate">{file.filename || file.contentType}</span>
								<span class="text-muted-foreground">{formatBytes(file.size)}</span>
							</Button>
						</li>
					{/each}
				</ul>
			{/if}
			{#if message.warnings?.length}
				<p class="flex items-start gap-1.5 text-xs text-amber-600 dark:text-amber-400">
					<TriangleAlert class="mt-0.5 size-3.5 shrink-0" />
					Parsed with warnings: {message.warnings.join('; ')}
				</p>
			{/if}
		</header>

		<Tabs.Root bind:value={tab} class="flex min-h-0 flex-1 flex-col gap-0">
			<div class="mx-4 mt-2 flex flex-wrap items-center gap-2 lg:mx-6">
				<Tabs.List>
					<Tabs.Trigger value="html" disabled={!message.hasHtml}>HTML</Tabs.Trigger>
					<Tabs.Trigger value="text" disabled={!message.hasText}>Text</Tabs.Trigger>
					<Tabs.Trigger value="headers">Headers</Tabs.Trigger>
					<Tabs.Trigger value="raw">Raw</Tabs.Trigger>
				</Tabs.List>
				{#if tab === 'html' && message.hasHtml}
					<div class="ml-auto flex items-center gap-2">
						<HtmlControls bind:images bind:width />
					</div>
				{/if}
			</div>
			<div class="mt-2 min-h-0 flex-1 border-t">
				<Tabs.Content value="html" class="h-full">
					{#if message.hasHtml}<HtmlPreview {id} {images} {width} />{/if}
				</Tabs.Content>
				<Tabs.Content value="text" class="h-full">
					<TextBlock url="{base}/text" />
				</Tabs.Content>
				<Tabs.Content value="headers" class="h-full overflow-auto">
					<table class="w-full font-mono text-xs">
						<tbody>
							{#each message.headers ?? [] as h, i (i)}
								<tr class="border-b align-top">
									<th class="py-1.5 pr-3 pl-4 text-left font-medium whitespace-nowrap lg:pl-6">
										{h.name}
									</th>
									<td class="py-1.5 pr-4 break-all">{h.value}</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</Tabs.Content>
				<Tabs.Content value="raw" class="h-full">
					<TextBlock url="{base}/raw" copy />
				</Tabs.Content>
			</div>
		</Tabs.Root>
	</article>
{/if}
