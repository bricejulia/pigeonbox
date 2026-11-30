import tailwindcss from '@tailwindcss/vite';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			compilerOptions: {
				// Force runes mode for the project, except for libraries. Can be removed in svelte 6.
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},
			// Output goes to build/app, embedded into the Go binary by web/embed.go.
			adapter: adapter({ pages: 'build/app', assets: 'build/app', fallback: 'index.html' })
		})
	],
	server: {
		// `bun run dev` proxies API calls to a local `pigeonbox serve`.
		proxy: { '/api': 'http://localhost:8025' }
	}
});
