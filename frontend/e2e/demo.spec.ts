import { test, expect } from '@playwright/test'

// Run with: npm ci && npx playwright install --with-deps chromium && npm run test:e2e

test('demo mode shows banner and labeled demo data without login', async ({ page }) => {
  await page.goto('/?demo=1')
  await expect(page.getByRole('note')).toContainText('Demonstration mode')
  await expect(page.getByText('Mtoni base')).toBeVisible()
})

test('real mode redirects unauthenticated visitors to login', async ({ page }) => {
  await page.goto('/')
  await expect(page).toHaveURL(/\/login/)
  await expect(page.getByRole('heading', { name: 'Sign in to this node' })).toBeVisible()
})

test('demo navigation reaches announcements and queues screens', async ({ page }) => {
  await page.goto('/?demo=1')
  await page.getByRole('link', { name: 'Announcements' }).click()
  await expect(page.getByRole('heading', { name: 'Central de avisos' })).toBeVisible()
  await page.getByRole('link', { name: 'Queues' }).click()
  await expect(page.getByText('Queues require a running node')).toBeVisible()
})

test('library search filters the demo collection', async ({ page }) => {
  await page.goto('/?demo=1#/library')
  await page.getByLabel('Search library').fill('water')
  await expect(page.getByText('Water care for small communities')).toBeVisible()
  await expect(page.getByText('Reading practice — level 1')).toBeHidden()
})

test('demo sync center explains the peer catalog without a backend', async ({ page }) => {
  await page.goto('/?demo=1#/sync')
  await expect(page.getByText('Available from authorized peers')).toBeVisible()
  await expect(page.getByText(/peer catalogs appear after a signed hello/)).toBeVisible()
})
