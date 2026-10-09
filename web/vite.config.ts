import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// API_PROXY_TARGET lets the containerized dev server reach the api service.
const apiTarget = process.env.API_PROXY_TARGET ?? 'http://localhost:8080';

export default defineConfig({
	plugins: [svelte()],
	build: {
		outDir: 'dist',
		emptyOutDir: true,
		target: 'es2020'
	},
	server: {
		port: 5173,
		strictPort: true,
		proxy: {
			'/api': apiTarget
		},
		// Bind mounts from a macOS host do not reliably deliver inotify events.
		watch: process.env.VITE_USE_POLLING ? { usePolling: true, interval: 300 } : undefined
	}
});
