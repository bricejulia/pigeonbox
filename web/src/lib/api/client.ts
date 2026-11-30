import createClient, { type Middleware } from 'openapi-fetch';
import type { paths } from './schema.js';

/** Typed client for the pigeonbox API, generated from the OpenAPI spec (`bun run gen:api`). */
export const api = createClient<paths>({ baseUrl: '' });

const unauthorizedHandlers = new Set<() => void>();

/** Calls handler whenever an API call returns 401 (session expired or logged out). */
export function onUnauthorized(handler: () => void): () => void {
	unauthorizedHandlers.add(handler);
	return () => unauthorizedHandlers.delete(handler);
}

const authWatcher: Middleware = {
	onResponse({ response }) {
		if (response.status === 401) for (const h of unauthorizedHandlers) h();
	}
};
api.use(authWatcher);
