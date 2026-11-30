import { api, onUnauthorized } from '#lib/api/client.js';
import type { Me } from '#lib/api/types.js';

class Session {
	/** loading until /auth/me answered; anonymous on 401. */
	status = $state<'loading' | 'anonymous' | 'authenticated' | 'error'>('loading');
	me = $state<Me | null>(null);

	constructor() {
		onUnauthorized(() => {
			this.me = null;
			this.status = 'anonymous';
		});
	}

	get dev() {
		return this.me?.authMode === 'none';
	}

	get isAdmin() {
		return this.me?.role === 'admin';
	}

	async load() {
		const { data, response } = await api.GET('/api/v1/auth/me');
		if (data) {
			this.me = data;
			this.status = 'authenticated';
		} else if (response.status === 401) {
			this.status = 'anonymous';
		} else {
			this.status = 'error';
		}
	}

	/** Full-page navigation: the login is a redirect chain through the IdP. */
	login(returnTo = location.pathname + location.search) {
		const clean = returnTo.replace(/[?&]login_error=[^&]*/, '').replace(/\?$/, '') || '/';
		location.href = `/api/v1/auth/login?return_to=${encodeURIComponent(clean)}`;
	}

	async logout() {
		await api.POST('/api/v1/auth/logout');
		location.href = '/';
	}
}

export const session = new Session();
