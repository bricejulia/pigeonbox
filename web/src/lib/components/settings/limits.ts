/** Editable limit values; undefined = not set (inherit the default). */
export type LimitDraft = {
	maxMessages?: number;
	ttlSeconds?: number;
	maxMessageBytes?: number;
};

export const ttlUnits = { minutes: 60, hours: 3600, days: 86400 } as const;
export const sizeUnits = { KB: 1024, MB: 1024 * 1024 } as const;
export type TTLUnit = keyof typeof ttlUnits;
export type SizeUnit = keyof typeof sizeUnits;

/** Largest unit that divides v exactly, so the form shows round numbers. */
export function pick<U extends string>(
	v: number | undefined,
	units: Record<U, number>,
	fallback: U
): U {
	if (!v) return fallback;
	const best = (Object.entries(units) as [U, number][])
		.sort((a, b) => b[1] - a[1])
		.find(([, f]) => v % f === 0);
	return best ? best[0] : fallback;
}
