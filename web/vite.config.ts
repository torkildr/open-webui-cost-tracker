import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import tailwindcss from '@tailwindcss/vite';

// API_PROXY_TARGET lets the containerized dev server reach the api service.
const apiTarget = process.env.API_PROXY_TARGET ?? 'http://localhost:8080';
// Mirrors the server's BASE_PATH in dev. Production builds use relative URLs
// and the server injects <base href>, so one build works under any prefix.
const basePath = (process.env.BASE_PATH ?? '').replace(/^\/*/, '/').replace(/\/+$/, '');
// Dev only: act as the auth proxy and send AUTH_HEADER: DEV_AUTH_IDENTITY.
const authHeader = process.env.AUTH_HEADER;
const devIdentity = process.env.DEV_AUTH_IDENTITY;

export default defineConfig(({ command }) => ({
	base: command === 'serve' ? `${basePath}/` : './',
	plugins: [
		tailwindcss(),
		svelte(),
		{
			// The Go server injects <base href> into index.html; mirror it in dev so
			// relative URLs and client-side routes behave identically.
			name: 'base-href',
			apply: 'serve',
			transformIndexHtml: (html) => html.replace('<head>', `<head><base href="${basePath}/">`)
		}
	],
	build: {
		outDir: 'dist',
		emptyOutDir: true,
		target: 'es2020'
	},
	server: {
		port: 5173,
		strictPort: true,
		proxy: {
			[`${basePath}/api`]: {
				target: apiTarget,
				headers: authHeader && devIdentity ? { [authHeader]: devIdentity } : undefined
			}
		},
		// Bind mounts from a macOS host do not reliably deliver inotify events.
		watch: process.env.VITE_USE_POLLING ? { usePolling: true, interval: 300 } : undefined
	}
}));
