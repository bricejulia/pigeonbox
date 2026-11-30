<script lang="ts">
	import { resolve } from '$app/paths';
	import Paperclip from '@lucide/svelte/icons/paperclip';
	import type { MessageSummary } from '#lib/api/types.js';
	import { shortDate, who } from '#lib/format.js';

	let { message, selected }: { message: MessageSummary; selected: boolean } = $props();
</script>

<a
	href={resolve('/inboxes/[inboxId]/(mail)/[messageId]', {
		inboxId: message.inboxId,
		messageId: message.id
	})}
	data-message-id={message.id}
	aria-current={selected ? 'true' : undefined}
	class={[
		'relative block border-b px-4 py-2.5 outline-none hover:bg-muted/60 focus-visible:bg-muted',
		selected && 'bg-muted'
	]}
>
	{#if selected}<span class="absolute inset-y-0 left-0 w-0.5 bg-primary"></span>{/if}
	<div class="flex items-center gap-2">
		<span
			class={['size-1.5 shrink-0 rounded-full', message.isRead ? 'bg-transparent' : 'bg-sky-500']}
			aria-label={message.isRead ? undefined : 'Unread'}
		></span>
		<span class={['truncate', !message.isRead && 'font-semibold']}>{who(message.from)}</span>
		<span class="ml-auto flex shrink-0 items-center gap-1.5 text-xs text-muted-foreground">
			{#if message.hasAttachments}<Paperclip class="size-3.5" aria-label="Has attachments" />{/if}
			<time datetime={message.receivedAt}>{shortDate(message.receivedAt)}</time>
		</span>
	</div>
	<div class={['truncate pl-3.5', message.isRead ? 'text-muted-foreground' : 'font-medium']}>
		{message.subject || '(no subject)'}
	</div>
	<div class="truncate pl-3.5 text-xs text-muted-foreground">To: {who(message.to)}</div>
</a>
