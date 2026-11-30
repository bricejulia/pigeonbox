<script lang="ts">
	import LogOut from '@lucide/svelte/icons/log-out';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { session } from '#lib/stores/session.svelte.js';

	const me = $derived(session.me);
	const initials = $derived(
		(me?.name || me?.email || '?')
			.split(/[\s@.]+/)
			.filter(Boolean)
			.slice(0, 2)
			.map((w) => w[0]?.toUpperCase())
			.join('')
	);
</script>

{#if me}
	<DropdownMenu.Root>
		<DropdownMenu.Trigger
			class="flex min-w-0 flex-1 items-center gap-2 rounded-md p-1 text-left hover:bg-sidebar-accent max-md:justify-center"
			aria-label="Account"
		>
			<span
				class="grid size-7 shrink-0 place-items-center rounded-full bg-gradient-to-br from-sky-500 to-indigo-500 text-[11px] font-semibold text-white"
			>
				{initials}
			</span>
			<span class="min-w-0 leading-tight max-md:hidden">
				<span class="block truncate text-sm font-medium">{me.name || me.email}</span>
				<span class="block truncate text-[11px] text-muted-foreground">
					{session.dev ? 'dev mode' : 'SSO'} · {me.role}
				</span>
			</span>
		</DropdownMenu.Trigger>
		<DropdownMenu.Content side="top" align="start" class="w-56">
			<DropdownMenu.Label class="font-normal">
				<div class="truncate text-sm font-medium">{me.name || me.email}</div>
				<div class="truncate text-xs text-muted-foreground">{me.email}</div>
			</DropdownMenu.Label>
			{#if !session.dev}
				<DropdownMenu.Separator />
				<DropdownMenu.Item onclick={() => session.logout()}>
					<LogOut class="size-4" /> Log out
				</DropdownMenu.Item>
			{/if}
		</DropdownMenu.Content>
	</DropdownMenu.Root>
{/if}
