import type { Address } from '#lib/api/types.js';

const time = new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit' });
const dayMonth = new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'short' });
const full = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' });
const long = new Intl.DateTimeFormat(undefined, { dateStyle: 'full', timeStyle: 'medium' });

/** Compact list date: time today, day+month this year, else full date. */
export function shortDate(iso: string, now = new Date()): string {
	const d = new Date(iso);
	if (d.toDateString() === now.toDateString()) return time.format(d);
	if (d.getFullYear() === now.getFullYear()) return dayMonth.format(d);
	return full.format(d);
}

export function longDate(iso: string): string {
	return long.format(new Date(iso));
}

/** "Name" when present, else the address. */
export function who(list: Address[] | null | undefined): string {
	if (!list?.length) return '(nobody)';
	return list.map((a) => a.name || a.address).join(', ');
}

export function formatAddress(a: Address): string {
	return a.name ? `${a.name} <${a.address}>` : a.address;
}

export function formatBytes(n: number): string {
	if (n < 1024) return `${n} B`;
	const units = ['KB', 'MB', 'GB'];
	let v = n / 1024;
	let i = 0;
	while (v >= 1024 && i < units.length - 1) {
		v /= 1024;
		i++;
	}
	return `${v < 10 ? v.toFixed(1) : Math.round(v)} ${units[i]}`;
}
