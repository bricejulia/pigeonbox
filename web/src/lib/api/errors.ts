/** Human message of an RFC 9457 problem returned by the API. */
export function problem(error: unknown, fallback = 'Something went wrong'): string {
	if (error && typeof error === 'object' && 'detail' in error && typeof error.detail === 'string') {
		// Server messages are lowercase sentences (Go convention).
		return error.detail.charAt(0).toUpperCase() + error.detail.slice(1);
	}
	return fallback;
}
