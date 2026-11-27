import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// base './' keeps the built demo relocatable (GitHub Pages subpath).
export default defineConfig({
  base: './',
  plugins: [react()],
  server: { port: 5173 },
  build: { sourcemap: false, chunkSizeWarningLimit: 700 },
})
