/** Demo mode is chosen at build time via `vite build --mode demo`,
 *  via VITE_DEMO_MODE=true, or at runtime with `?demo=1`.
 *  Demo data lives in demo/data.ts and is clearly labeled in the interface. */
export function isDemoMode(): boolean {
  return (
    import.meta.env.MODE === 'demo' ||
    import.meta.env.VITE_DEMO_MODE === 'true' ||
    new URLSearchParams(window.location.search).has('demo')
  )
}
