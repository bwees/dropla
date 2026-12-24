import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

const apiTarget = process.env.API_PROXY_TARGET ?? 'http://127.0.0.1:3000/api';

export default defineConfig({
	plugins: [tailwindcss(), sveltekit()],
	server: {
		proxy: {
			// changeOrigin must stay false: the server compares the Origin header of a
			// change with Host, and refuses it if they are different.
			'/api': {
				target: apiTarget,
				ws: true,
				changeOrigin: false,
				rewrite: (path) => path.replace(/^\/api/, '')
			},
			// Public download and CLI-upload endpoints live outside /api because they
			// are plain browser navigations that must carry the unlock cookie. Only the
			// sub-paths are proxied; /s/<token> itself is a SvelteKit route.
			'^/s/[^/]+/(all\\.zip|f/.+)$': {
				target: apiTarget.replace(/\/api\/?$/, ''),
				changeOrigin: false
			}
		}
	}
});
