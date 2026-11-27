/** Demo mode: build with `vite build --mode demo`, set VITE_DEMO_MODE=true,
 *  or open with ?demo=1. Demo data lives in demo/data.ts and is labeled in the UI. */
export function isDemoMode(): boolean {
  return (
    import.meta.env.MODE === 'demo' ||
    import.meta.env.VITE_DEMO_MODE === 'true' ||
    new URLSearchParams(window.location.search).has('demo')
  )
}
