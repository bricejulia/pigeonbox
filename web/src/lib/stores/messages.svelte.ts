import { api } from '#lib/api/client.js';
import type { MessageSummary } from '#lib/api/types.js';
import { live } from './live.svelte.js';

export type Filters = { search: string; attachments: boolean };

const pageSize = 50;

/** Messages of one inbox: paged, filtered, kept current by live events. */
export class MessageList {
	items = $state<MessageSummary[]>([]);
	loading = $state(false);
	loaded = $state(false);
	error = $state<string | null>(null);
	#cursor: string | undefined;
	#generation = 0;
	readonly inboxId: string;
	#filters: Filters = { search: '', attachments: false };

	constructor(inboxId: string) {
		this.inboxId = inboxId;
	}

	get hasMore() {
		return this.#cursor !== undefined;
	}

	get filtered() {
		return this.#filters.search !== '' || this.#filters.attachments;
	}

	/** Replaces the list with the first page for filters. */
	async reload(filters: Filters = this.#filters) {
		this.#filters = filters;
		this.#cursor = undefined;
		await this.#fetch(true);
	}

	async more() {
		if (this.loading || !this.hasMore) return;
		await this.#fetch(false);
	}

	async #fetch(reset: boolean) {
		const gen = reset ? ++this.#generation : this.#generation;
		this.loading = true;
		const { data, error } = await api.GET('/api/v1/inboxes/{inboxId}/messages', {
			params: {
				path: { inboxId: this.inboxId },
				query: {
					limit: pageSize,
					search: this.#filters.search || undefined,
					has_attachments: this.#filters.attachments ? 'true' : undefined,
					cursor: reset ? undefined : this.#cursor
				}
			}
		});
		// A newer reload started meanwhile: drop this stale response.
		if (gen !== this.#generation) return;
		this.loading = false;
		if (error || !data) {
			this.error = error?.detail ?? 'Could not load messages';
			return;
		}
		const page = data.messages ?? [];
		this.items = reset ? page : [...this.items, ...page];
		this.#cursor = data.nextCursor || undefined;
		this.error = null;
		this.loaded = true;
	}

	/** Applies live events; returns the unsubscribe function. */
	follow(): () => void {
		return live.subscribe((name, data) => {
			switch (name) {
				case 'ready':
					void this.reload();
					break;
				case 'message.created': {
					const { message } = data as { message: MessageSummary };
					if (message.inboxId !== this.inboxId) return;
					// Server-side search semantics are not reproduced here.
					if (this.filtered) void this.reload();
					else if (!this.items.some((m) => m.id === message.id))
						this.items = [message, ...this.items];
					break;
				}
				case 'message.read': {
					const e = data as { id: string; isRead: boolean };
					const m = this.items.find((m) => m.id === e.id);
					if (m) m.isRead = e.isRead;
					break;
				}
				case 'message.deleted': {
					const e = data as { id: string };
					this.items = this.items.filter((m) => m.id !== e.id);
					break;
				}
				case 'inbox.pruned': {
					// Retention removed many messages at once: refetch.
					const e = data as { inboxId: string };
					if (e.inboxId === this.inboxId) void this.reload();
					break;
				}
				case 'inbox.cleared': {
					const e = data as { inboxId: string };
					if (e.inboxId === this.inboxId) {
						this.items = [];
						this.#cursor = undefined;
					}
					break;
				}
			}
		});
	}
}
