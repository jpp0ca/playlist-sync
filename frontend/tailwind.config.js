/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      fontFamily: {
        display: ['"Space Grotesk"', 'system-ui', '-apple-system', 'sans-serif'],
        body: ['"Plus Jakarta Sans"', 'system-ui', '-apple-system', 'sans-serif'],
        mono: ['"IBM Plex Mono"', 'ui-monospace', 'SFMono-Regular', 'Menlo', 'monospace'],
      },
      colors: {
        casing: 'var(--casing)',
        keycap: 'var(--keycap)',
        tray: 'var(--tray)',
        ink: 'var(--ink)',
        'ink-soft': 'var(--ink-soft)',
        'ink-muted': 'var(--ink-muted)',
        lcd: 'var(--lcd-bg-bot)',
        'lcd-text': 'var(--lcd-text)',
        'lcd-soft': 'var(--lcd-soft)',
        'lcd-dim': 'var(--lcd-dim)',
        'lcd-amber': 'var(--lcd-amber)',
        'lcd-green': 'var(--lcd-green)',
        'lcd-red': 'var(--lcd-red)',
        orange: {
          DEFAULT: 'var(--orange)',
          dark: 'var(--orange-dark)',
          ink: 'var(--orange-ink)',
        },
        spotify: {
          DEFAULT: 'var(--spotify)',
          dark: 'var(--spotify-dark)',
          ink: 'var(--spotify-ink)',
        },
        yt: {
          DEFAULT: 'var(--yt)',
          dark: 'var(--yt-dark)',
          ink: 'var(--yt-ink)',
        },
        mirror: {
          DEFAULT: 'var(--mirror)',
          ink: 'var(--mirror-ink)',
        },
      },
    },
  },
  plugins: [],
};
