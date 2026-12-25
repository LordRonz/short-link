import { expect, test, type Page } from '@playwright/test';

const link = { slug: 'example', link: 'https://example.com' };

async function signIn(page: Page, account: 'admin' | 'outsider') {
  await page.route('https://github.com/login/oauth/authorize**', (route) => {
    const params = new URL(route.request().url()).searchParams;
    const callback = new URL(params.get('redirect_uri')!);
    expect(callback.href).toBe(
      new URL('/api/auth/callback/github', page.url()).href,
    );
    expect(params.get('state')).toBeTruthy();
    callback.searchParams.set('state', params.get('state')!);
    callback.searchParams.set('code', account);
    return route.fulfill({ status: 302, headers: { location: callback.href } });
  });
  await page.getByRole('button', { name: 'Continue with GitHub' }).click();
}

test('guests cannot create links or use other auth endpoints', async ({
  request,
}) => {
  expect((await request.post('/api/new', { data: link })).status()).toBe(401);
  for (const path of [
    'sign-up/email',
    'sign-in/username',
    'update-user',
    'link-social',
  ]) {
    expect((await request.post(`/api/auth/${path}`)).status()).toBe(404);
  }
});

test('an unlisted GitHub ID cannot sign in or create a link', async ({
  page,
}) => {
  await page.goto('/login');
  await signIn(page, 'outsider');
  await expect(
    page.getByText('Sign-in failed.', { exact: false }),
  ).toBeVisible();
  await expect(page).toHaveURL(/\/login\?.*error=access_denied/);
  expect((await page.request.post('/api/new', { data: link })).status()).toBe(
    401,
  );
  await page.goto('/new');
  await expect(page).toHaveURL(/\/login$/);
});

test('the new link image stays centered on desktop and mobile', async ({
  page,
}) => {
  await page.goto('/new');
  await signIn(page, 'admin');
  await expect(page).toHaveURL(/\/new$/);
  const image = page.getByRole('img', { name: 'Shouko Nishimiya' });
  await expect(image).toBeVisible();

  for (const width of [1280, 390, 320]) {
    await page.setViewportSize({ width, height: 844 });
    const center = await image.evaluate((element) => {
      const { left, right } = element.getBoundingClientRect();
      return (left + right) / 2;
    });
    expect(center).toBeCloseTo(width / 2, 0);
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth),
    ).toBeLessThanOrEqual(width);
  }
});

test('admin can sign in, create a link and sign out', async ({ page }) => {
  await page.goto('/new?slug=example');
  await expect(page).toHaveURL(/\/login\?slug=example$/);
  await signIn(page, 'admin');
  await expect(page).toHaveURL(/\/new\?slug=example$/);
  await expect(page.getByLabel('Slug')).toHaveValue(link.slug);

  const cookies = await page.context().cookies();
  const session = cookies.find((cookie) =>
    cookie.name.endsWith('.session_data'),
  );
  expect(session?.httpOnly).toBe(true);
  expect(session?.expires).toBeLessThanOrEqual(Date.now() / 1000 + 3601);
  expect(cookies.some((cookie) => cookie.name.endsWith('.account_data'))).toBe(
    false,
  );

  const crossOrigin = await page.request.post('/api/new', {
    headers: { origin: 'https://other.example.com' },
    data: link,
  });
  expect(crossOrigin.status()).toBe(403);
  await page.getByLabel('Link', { exact: true }).fill(link.link);
  await page.getByRole('button', { name: 'Shorten!' }).click();
  await expect(page.getByText(/new link created/i)).toBeVisible();
  await page.goto('/login');
  await expect(page).toHaveURL(/\/new$/);
  await page.getByRole('button', { name: 'Sign out' }).click();
  await expect(page).toHaveURL(/\/login$/);
  expect((await page.request.post('/api/new', { data: link })).status()).toBe(
    401,
  );
});
