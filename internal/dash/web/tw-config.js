// Tailwind theme for the Aspis dashboard (option B, "Nightwatch").
tailwind.config = {
  theme: {
    extend: {
      fontFamily: { sans: ['Geist', 'system-ui', 'sans-serif'], mono: ['Geist Mono', 'ui-monospace', 'monospace'] },
      colors: {
        night: { 950: '#0c0b0a', 900: '#121110', 850: '#171614', 800: '#1d1b19', 700: '#2a2724', 600: '#3a3632' },
        amber: { brand: '#c8873a', soft: '#f0c27a' },
        ok: '#5fd38d',
      },
    },
  },
}
