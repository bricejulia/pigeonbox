import { api } from '#lib/api/client.js';
import type { InboxSummary } from '#lib/api/types.js';
import { live } from './live.svelte.js';

class Inboxes {
	list = $state<InboxSummary[]>([]);
	loaded = $state(false);
	error = $state<string | null>(null);
	#timer: ReturnType<typeof setTimeout> | undefined;
	#started = false;

	async load() {
		const { data, error } = await api.GET('/api/v1/inboxes');
		if (error || !data) {
			this.error = error?.detail ?? 'Could not load inboxes';
			return;
		}
		this.list = data.inboxes ?? [];
		this.error = null;
		this.loaded = true;
	}

	byId(id: string | undefined) {
		return this.list.find((i) => i.id === id);
	}

	/** Loads once and keeps unread counts in sync with live events. */
	start() {
		if (this.#started) return;
		this.#started = true;
		void this.load();
		live.subscribe((name) => {
			// Unread counts depend on state we don't hold (was a deleted
			// message unread?): refetch, coalescing bursts of events.
			clearTimeout(this.#timer);
			this.#timer = setTimeout(() => void this.load(), name === 'ready' ? 0 : 150);
		});
	}
}

export const inboxes = new Inboxes();
