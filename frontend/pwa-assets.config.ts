import { defineConfig, minimal2023Preset } from '@vite-pwa/assets-generator/config'

// Generates the PNG icons in public/ from public/icon.svg (`npm run icons`).
export default defineConfig({
  headLinkOptions: { preset: '2023' },
  preset: {
    ...minimal2023Preset,
    // Opaque dark background on iOS, matching the app's theme color.
    apple: { ...minimal2023Preset.apple, padding: 0, resizeOptions: { background: '#111827' } },
    maskable: { ...minimal2023Preset.maskable, padding: 0, resizeOptions: { background: '#111827' } },
  },
  images: ['public/icon.svg'],
})
