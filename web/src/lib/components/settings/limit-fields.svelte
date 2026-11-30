<script lang="ts">
	import { untrack } from 'svelte';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as Select from '#lib/components/ui/native-select/index.js';
	import type { LimitValues } from '#lib/api/types.js';
	import { formatBytes } from '#lib/format.js';
	import {
		pick,
		sizeUnits,
		ttlUnits,
		type LimitDraft,
		type SizeUnit,
		type TTLUnit
	} from './limits.js';

	let {
		value = $bindable(),
		defaults,
		serverMax,
		required = false
	}: {
		value: LimitDraft;
		/** Shown as placeholders when a field is empty (inbox overrides). */
		defaults?: LimitValues;
		serverMax: number;
		required?: boolean;
	} = $props();

	// Units are chosen once from the initial values; parents re-key on reload.
	let ttlUnit = $state<TTLUnit>(
		untrack(() => pick(value.ttlSeconds ?? defaults?.ttlSeconds, ttlUnits, 'days'))
	);
	let sizeUnit = $state<SizeUnit>(
		untrack(() => pick(value.maxMessageBytes ?? defaults?.maxMessageBytes, sizeUnits, 'MB'))
	);

	const num = (s: string) => (s.trim() === '' ? undefined : Number(s));
	const shown = (v: number | undefined, f: number) => (v === undefined ? '' : String(v / f));
	const placeholder = (v: number | undefined, f: number) =>
		v === undefined ? '' : `Default: ${+(v / f).toFixed(2)}`;
</script>

<div class="grid gap-4 sm:grid-cols-3">
	<div class="space-y-1.5">
		<Label for="lim-count">Max messages</Label>
		<Input
			id="lim-count"
			type="number"
			min="1"
			max="1000000"
			step="1"
			{required}
			value={shown(value.maxMessages, 1)}
			placeholder={placeholder(defaults?.maxMessages, 1)}
			oninput={(e: Event) => (value.maxMessages = num((e.currentTarget as HTMLInputElement).value))}
		/>
		<p class="text-xs text-muted-foreground">Oldest are removed beyond this.</p>
	</div>
	<div class="space-y-1.5">
		<Label for="lim-ttl">Keep messages for</Label>
		<div class="flex gap-1.5">
			<Input
				id="lim-ttl"
				type="number"
				min="1"
				step="any"
				{required}
				class="min-w-0"
				value={shown(value.ttlSeconds, ttlUnits[ttlUnit])}
				placeholder={placeholder(defaults?.ttlSeconds, ttlUnits[ttlUnit])}
				oninput={(e: Event) => {
					const n = num((e.currentTarget as HTMLInputElement).value);
					value.ttlSeconds = n === undefined ? undefined : Math.round(n * ttlUnits[ttlUnit]);
				}}
			/>
			<Select.Root
				value={ttlUnit}
				aria-label="Retention unit"
				onchange={(e: Event) => {
					ttlUnit = (e.currentTarget as HTMLSelectElement).value as TTLUnit;
				}}
			>
				{#each Object.keys(ttlUnits) as u (u)}<Select.Option value={u}>{u}</Select.Option>{/each}
			</Select.Root>
		</div>
		<p class="text-xs text-muted-foreground">1 minute to 365 days.</p>
	</div>
	<div class="space-y-1.5">
		<Label for="lim-size">Max message size</Label>
		<div class="flex gap-1.5">
			<Input
				id="lim-size"
				type="number"
				min="1"
				step="any"
				{required}
				class="min-w-0"
				value={shown(value.maxMessageBytes, sizeUnits[sizeUnit])}
				placeholder={placeholder(defaults?.maxMessageBytes, sizeUnits[sizeUnit])}
				oninput={(e: Event) => {
					const n = num((e.currentTarget as HTMLInputElement).value);
					value.maxMessageBytes = n === undefined ? undefined : Math.round(n * sizeUnits[sizeUnit]);
				}}
			/>
			<Select.Root
				value={sizeUnit}
				aria-label="Size unit"
				onchange={(e: Event) => {
					sizeUnit = (e.currentTarget as HTMLSelectElement).value as SizeUnit;
				}}
			>
				{#each Object.keys(sizeUnits) as u (u)}<Select.Option value={u}>{u}</Select.Option>{/each}
			</Select.Root>
		</div>
		<p class="text-xs text-muted-foreground">Server maximum: {formatBytes(serverMax)}.</p>
	</div>
</div>
