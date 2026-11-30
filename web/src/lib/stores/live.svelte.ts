import type { components } from '#lib/api/schema.js';

type Schemas = components['schemas'];

/** Events of GET /api/v1/events, keyed by SSE event name. */
export type LiveEvents = {
	ready: Schemas['StreamReady'];
	'message.created': Schemas['MessageCreatedEvent'];
	'message.read': Schemas['MessageReadEvent'];
	'message.deleted': Schemas['MessageDeletedEvent'];
	'inbox.cleared': Schemas['InboxClearedEvent'];
	'inbox.pruned': Schemas['InboxPrunedEvent'];
	'inbox.changed': Schemas['InboxChangedEvent'];
};

type Handler = <K extends keyof LiveEvents>(name: K, data: LiveEvents[K]) => void;

const names: (keyof LiveEvents)[] = [
	'ready',
	'message.created',
	'message.read',
	'message.deleted',
	'inbox.cleared',
	'inbox.pruned',
	'inbox.changed'
];

class Live {
	/** connecting until the first `ready`, offline while EventSource retries. */
	status = $state<'connecting' | 'live' | 'offline'>('connecting');
	#handlers = new Set<Handler>();
	#source: EventSource | null = null;

	/** Opens the shared stream on first use. */
	#connect() {
		if (this.#source || typeof EventSource === 'undefined') return;
		const source = new EventSource('/api/v1/events');
		this.#source = source;
		source.onerror = () => {
			this.status = 'offline';
		};
		for (const name of names) {
			source.addEventListener(name, (e) => {
				if (name === 'ready') this.status = 'live';
				const data = JSON.parse((e as MessageEvent<string>).data) as LiveEvents[typeof name];
				for (const h of this.#handlers) h(name, data);
			});
		}
	}

	/**
	 * Calls handler for every event. A `ready` event follows each (re)connect:
	 * events missed meanwhile are not replayed, so refetch on it.
	 * Returns an unsubscribe function, suitable for $effect cleanup.
	 */
	subscribe(handler: Handler): () => void {
		this.#connect();
		this.#handlers.add(handler);
		return () => this.#handlers.delete(handler);
	}
}

export const live = new Live();
