import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

export default defineConfig({
	plugins: [sveltekit()],
	// unkernel loads its wasm with new URL(..., import.meta.url); we pass the
	// URL ourselves, and keep it out of the dependency pre-bundler.
	optimizeDeps: { exclude: ['unkernel'] },
	ssr: { external: ['unkernel'] },
	server: {
		headers: {
			'Cross-Origin-Opener-Policy': 'same-origin',
			'Cross-Origin-Embedder-Policy': 'credentialless'
		}
	}
});
