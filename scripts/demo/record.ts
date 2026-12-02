// Record the README demo GIFs: starts a throwaway pigeonbox, drives the UI with
// Playwright and converts each scene's video to docs/demo/<scene>.gif.
// Usage (from the repo root): make web build && make demo   — needs ffmpeg and curl.
// Record some scenes only: bun run record.ts live message
import { chromium, type Browser, type Page } from 'playwright';
import { mkdtempSync, readdirSync, rmSync, mkdirSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';

const root = resolve(import.meta.dir, '../..');
const bin = join(root, 'bin/pigeonbox');
const outDir = join(root, 'docs/demo');
const mails = join(import.meta.dir, 'mails');
const HTTP = 8125;
const SMTP = 1125;
const base = `http://localhost:${HTTP}`;
const size = { width: 1280, height: 760 };

const dataDir = mkdtempSync(join(tmpdir(), 'pigeonbox-demo-'));
const videoDir = join(dataDir, 'videos');

// CLI subcommand: flags go before positional args.
function run(cmd: string[], ...args: string[]): string {
	const p = Bun.spawnSync([bin, ...cmd, '--data-dir', dataDir, ...args], { stderr: 'pipe' });
	if (p.exitCode !== 0) throw new Error(`pigeonbox ${[...cmd, ...args].join(' ')}: ${p.stderr.toString()}`);
	return p.stdout.toString();
}

type Creds = { user: string; pass: string };
function createInbox(name: string): Creds {
	const out = run(['inbox', 'create'], name);
	const field = (k: string) => out.match(new RegExp(`^${k}: *(.+)$`, 'm'))?.[1].trim() ?? '';
	return { user: field('Username'), pass: field('Password') };
}

async function send(creds: Creds, file: string) {
	const p = Bun.spawn(
		['curl', '-sS', `smtp://localhost:${SMTP}`, '--user', `${creds.user}:${creds.pass}`,
			'--mail-from', 'noreply@acme-shop.test', '--mail-rcpt', 'alice@example.com',
			'--upload-file', join(mails, file)],
		{ stderr: 'inherit' }
	);
	if ((await p.exited) !== 0) throw new Error(`send ${file} failed`);
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

// --- fake cursor: headless video has none ---------------------------------
const cursorScript = `
addEventListener('DOMContentLoaded', () => {
	const c = document.createElement('div');
	c.id = '__cursor';
	c.style.cssText = 'position:fixed;z-index:2147483647;pointer-events:none;width:22px;height:22px;left:-40px;top:-40px;transition:transform .1s';
	c.innerHTML = '<svg viewBox="0 0 24 24" width="22" height="22"><path d="M4 2l15 11-6.5 1 3.5 7-3 1.5-3.5-7L4 20z" fill="#111" stroke="#fff" stroke-width="1.5" stroke-linejoin="round"/></svg>';
	document.body.appendChild(c);
	addEventListener('mousemove', (e) => { c.style.left = e.clientX - 3 + 'px'; c.style.top = e.clientY - 2 + 'px'; }, true);
	addEventListener('mousedown', () => (c.style.transform = 'scale(.8)'), true);
	addEventListener('mouseup', () => (c.style.transform = ''), true);
});`;

let mouse = { x: size.width / 2, y: size.height / 2 };
async function moveTo(page: Page, selector: string | ReturnType<Page['locator']>) {
	const loc = typeof selector === 'string' ? page.locator(selector).first() : selector;
	await loc.scrollIntoViewIfNeeded();
	const box = await loc.boundingBox();
	if (!box) throw new Error(`no box for ${selector}`);
	const to = { x: box.x + box.width / 2, y: box.y + box.height / 2 };
	const dist = Math.hypot(to.x - mouse.x, to.y - mouse.y);
	await page.mouse.move(to.x, to.y, { steps: Math.max(8, Math.round(dist / 18)) });
	mouse = to;
	return loc;
}
async function click(page: Page, selector: string | ReturnType<Page['locator']>, pause = 500) {
	const loc = await moveTo(page, selector);
	await sleep(150);
	await loc.click();
	await sleep(pause);
}
async function type(page: Page, text: string) {
	await page.keyboard.type(text, { delay: 70 });
}

// --- scenes ----------------------------------------------------------------
type Ctx = { page: Page; shop: Creds; shopId: string };
const scenes: Record<string, (c: Ctx) => Promise<void>> = {
	// Empty inbox, mails sent over SMTP pop in live (SSE).
	async live({ page, shop }) {
		await sleep(1200);
		for (const f of ['1-welcome.eml', '2-order.eml', '3-reset.eml', '4-digest.eml']) {
			await send(shop, f);
			await sleep(1100);
		}
		await sleep(400);
		await click(page, page.getByText('Welcome to Acme Shop, Alice!'), 2200);
	},

	// Open a message, go through its views.
	async message({ page }) {
		await sleep(600);
		await click(page, page.getByText('Order #10482 confirmed'), 1800);
		for (const tab of ['Text', 'Headers', 'Raw', 'HTML']) {
			await click(page, page.getByRole('tab', { name: tab, exact: true }), 1400);
		}
		await click(page, page.getByText('Welcome to Acme Shop, Alice!'), 1600);
	},

	// Create an inbox from the UI, get its SMTP settings and app snippets.
	async inbox({ page }) {
		await sleep(600);
		await click(page, page.getByRole('button', { name: 'New inbox' }), 500);
		await type(page, 'Staging');
		await sleep(300);
		await click(page, page.getByRole('button', { name: 'Create', exact: true }), 1500);
		await click(page, page.getByRole('button', { name: 'Show password' }), 1200);
		for (const tab of ['Symfony', 'Laravel', 'Node']) {
			await click(page, page.getByRole('tab', { name: tab, exact: true }), 1300);
		}
		await click(page, page.getByRole('button', { name: 'Copy Node snippet' }), 1500);
	},

	// Invite a user, then give people access to one inbox.
	async access({ page }) {
		await sleep(500);
		await click(page, page.getByRole('link', { name: 'Users' }), 1200);
		await click(page, page.getByRole('button', { name: 'Invite user' }), 500);
		await type(page, 'dave@example.com');
		await sleep(300);
		await click(page, page.getByRole('button', { name: 'Invite', exact: true }), 1500);
		await click(page, page.getByRole('link', { name: /^acme-shop/ }), 900);
		await click(page, page.getByLabel('Inbox settings'), 1000);
		const email = page.getByRole('textbox', { name: 'Email of the user to add' });
		await click(page, email, 200);
		await type(page, 'alice@example.com');
		await click(page, page.getByRole('button', { name: 'Add', exact: true }), 1200);
		await click(page, email, 200);
		await type(page, 'bob@example.com');
		await click(page, page.getByRole('button', { name: 'Add', exact: true }), 1200);
		// Native <select>: its popup isn't captured, so pick the value directly.
		const role = await moveTo(page, page.getByRole('combobox', { name: 'Role of bob@example.com' }));
		await sleep(300);
		await role.selectOption('manager');
		await sleep(1800);
	}
};

// Where each scene starts.
const startAt: Record<string, (c: Ctx) => string> = {
	live: (c) => `/inboxes/${c.shopId}`,
	message: (c) => `/inboxes/${c.shopId}`,
	inbox: (c) => `/inboxes/${c.shopId}`,
	access: (c) => `/inboxes/${c.shopId}`
};

async function record(browser: Browser, name: string, ctx: Omit<Ctx, 'page'>) {
	const context = await browser.newContext({
		viewport: size,
		colorScheme: 'light',
		recordVideo: { dir: videoDir, size },
		permissions: ['clipboard-read', 'clipboard-write']
	});
	await context.addInitScript(cursorScript);
	// Show a regular SSO admin instead of the dev-mode (auth none) banner.
	await context.route('**/api/v1/auth/me', async (route) => {
		const res = await route.fetch();
		const me = await res.json();
		await route.fulfill({
			response: res,
			json: { ...me, authMode: 'oidc', name: 'Jordan Lee', email: 'jordan@example.com' }
		});
	});
	const page = await context.newPage();
	page.setDefaultTimeout(10_000);
	mouse = { x: size.width / 2, y: size.height / 2 };
	const started = Date.now();
	await page.goto(base + startAt[name]({ ...ctx, page }));
	// SSE keeps the network busy: wait for the message list instead of networkidle.
	await page.locator('[aria-label="Messages"]').waitFor();
	await sleep(300);
	const lead = (Date.now() - started) / 1000; // trimmed: blank page while loading
	await page.mouse.move(mouse.x, mouse.y);
	await scenes[name]({ ...ctx, page });
	await sleep(600);
	const video = await page.video()!.path();
	await context.close();
	toGif(video, join(outDir, `${name}.gif`), lead);
}

function toGif(src: string, dst: string, skip: number) {
	const filters =
		'fps=12,scale=960:-1:flags=lanczos,split[a][b];[a]palettegen=max_colors=128:stats_mode=diff[p];[b][p]paletteuse=dither=bayer:bayer_scale=5:diff_mode=rectangle';
	const p = Bun.spawnSync(
		['ffmpeg', '-y', '-loglevel', 'error', '-ss', skip.toFixed(2), '-i', src, '-filter_complex', filters, dst],
		{ stderr: 'inherit' }
	);
	if (p.exitCode !== 0) throw new Error(`ffmpeg failed for ${dst}`);
	console.log(`wrote ${dst} (${(Bun.file(dst).size / 1e6).toFixed(1)} MB)`);
}

// --- main ------------------------------------------------------------------
const wanted = process.argv.slice(2).length ? process.argv.slice(2) : Object.keys(scenes);
mkdirSync(outDir, { recursive: true });

const server = Bun.spawn(
	[bin, 'serve', '--auth', 'none', '--data-dir', dataDir, '--http-addr', `:${HTTP}`,
		'--smtp-addr', `:${SMTP}`, '--smtp-public-addr', 'smtp.example.com:1025', '--log-level', 'error'],
	{ stdout: 'ignore', stderr: 'inherit' }
);
let browser: Browser | undefined;
try {
	for (let i = 0; ; i++) {
		if (i > 100) throw new Error('server did not start');
		if (await fetch(`${base}/healthz`).then((r) => r.ok, () => false)) break;
		await sleep(100);
	}

	const shop = createInbox('acme-shop');
	for (const [email, name] of [
		['alice@example.com', 'Alice Martin'],
		['bob@example.com', 'Bob Dupont'],
		['carol@example.com', 'Carol Smith']
	]) run(['user', 'create'], '--name', name, email);
	const inboxes = await fetch(`${base}/api/v1/inboxes`).then((r) => r.json());
	const shopId: string = (inboxes.inboxes ?? inboxes).find((b: { name: string }) => b.name === 'acme-shop').id;

	browser = await chromium.launch();
	// Scenes after "live" need its messages.
	if (!wanted.includes('live')) for (const f of readdirSync(mails).sort()) await send(shop, f);
	for (const name of wanted) {
		if (!scenes[name]) throw new Error(`unknown scene ${name}`);
		console.log(`recording ${name}…`);
		await record(browser, name, { shop, shopId });
	}
} finally {
	await browser?.close();
	server.kill();
	await server.exited;
	rmSync(dataDir, { recursive: true, force: true });
}
