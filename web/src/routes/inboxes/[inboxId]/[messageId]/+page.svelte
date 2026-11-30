<script lang="ts">
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';

	// Placeholder until the message view lands (#55). Opening marks the message read.
	const detail = $derived(
		api.GET('/api/v1/messages/{id}', { params: { path: { id: page.params.messageId ?? '' } } })
	);
</script>

{#await detail then { data }}
	<div class="p-6">
		<h2 class="text-lg font-semibold">{data?.subject}</h2>
	</div>
{/await}
