import type { SMTPSettings } from '#lib/api/types.js';

export type Snippet = { id: string; label: string; file?: string; code: string };

/** Copy-paste configuration for common stacks. `mask` replaces the password for display. */
export function snippets(s: SMTPSettings, mask?: string): Snippet[] {
	const tls = s.startTls;
	const pass = mask ?? s.password;
	const dsnUser = encodeURIComponent(s.username);
	// The mask is display-only: encoding it would show %E2%80%A2 instead of bullets.
	const dsnPass = mask ?? encodeURIComponent(s.password);
	return [
		{
			id: 'env',
			label: 'Env',
			file: '.env',
			code: [
				`SMTP_HOST=${s.host}`,
				`SMTP_PORT=${s.port}`,
				`SMTP_USERNAME=${s.username}`,
				`SMTP_PASSWORD=${pass}`
			].join('\n')
		},
		{
			id: 'laravel',
			label: 'Laravel',
			file: '.env',
			code: [
				'MAIL_MAILER=smtp',
				`MAIL_HOST=${s.host}`,
				`MAIL_PORT=${s.port}`,
				`MAIL_USERNAME=${s.username}`,
				`MAIL_PASSWORD=${pass}`,
				`MAIL_ENCRYPTION=${tls ? 'tls' : 'null'}`
			].join('\n')
		},
		{
			id: 'symfony',
			label: 'Symfony',
			file: '.env.local',
			code: `MAILER_DSN=smtp://${dsnUser}:${dsnPass}@${s.host}:${s.port}${tls ? '' : '?verify_peer=0'}`
		},
		{
			id: 'node',
			label: 'Node',
			file: 'mailer.js',
			code: [
				"import nodemailer from 'nodemailer';",
				'',
				'export const transport = nodemailer.createTransport({',
				`  host: '${s.host}',`,
				`  port: ${s.port},`,
				'  secure: false,',
				...(s.requireTls ? ['  requireTLS: true,'] : []),
				`  auth: { user: '${s.username}', pass: '${pass}' }`,
				'});'
			].join('\n')
		},
		{
			id: 'curl',
			label: 'curl',
			file: 'test it',
			code: [
				`printf 'Subject: Hello from pigeonbox\\r\\n\\r\\nIt works.\\r\\n' | \\`,
				`  curl smtp://${s.host}:${s.port} ${tls ? '--ssl ' : ''}\\`,
				`    --user '${s.username}:${pass}' \\`,
				`    --mail-from app@example.com --mail-rcpt test@example.com -T -`
			].join('\n')
		}
	];
}
