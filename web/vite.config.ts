import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import tailwindcss from '@tailwindcss/vite';

const apiTarget = process.env.API_PROXY_TARGET ?? 'http://localhost:8080';
// Dev only; production builds are relative and the server injects <base href>.
const basePath = (process.env.BASE_PATH ?? '').replace(/^\/*/, '/').replace(/\/+$/, '');
// Dev only: act as the auth proxy.
const authHeader = process.env.AUTH_HEADER;
const devIdentity = process.env.DEV_AUTH_IDENTITY;

export default defineConfig(({ command }) => ({
	base: command === 'serve' ? `${basePath}/` : './',
	plugins: [
		tailwindcss(),
		svelte(),
		{
			// Mirrors the <base href> the Go server injects.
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
		// macOS bind mounts do not reliably deliver inotify events.
		watch: process.env.VITE_USE_POLLING ? { usePolling: true, interval: 300 } : undefined
	}
}));
