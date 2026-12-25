import assert from 'node:assert/strict';
import { test } from 'node:test';

import './e2e/mock-github.cjs';

const origin = 'https://links.example.com';
process.env.BETTER_AUTH_URL = origin;
process.env.BETTER_AUTH_SECRET = 'only-for-tests-32-characters-or-longer';
process.env.GITHUB_CLIENT_ID = 'test-client';
process.env.GITHUB_CLIENT_SECRET = 'test-secret';

function cookies(response) {
  return response.headers
    .getSetCookie()
    .map((header) => header.split(';')[0])
    .join('; ');
}

test('no configured admins means no access', async () => {
  process.env.ADMIN_GITHUB_IDS = '';
  const { auth, isAdmin } = await import('../src/lib/auth.ts?empty');
  assert.equal(auth, null);
  assert.equal(await isAdmin(new Headers()), false);
});

test('a session survives a restart but not removal from the list or expiry', async (t) => {
  process.env.ADMIN_GITHUB_IDS = '456';
  const { auth } = await import('../src/lib/auth.ts');
  const start = await auth.handler(
    new Request(`${origin}/api/auth/sign-in/social`, {
      method: 'POST',
      headers: { origin, 'Content-Type': 'application/json' },
      body: JSON.stringify({ provider: 'github', callbackURL: '/new' }),
    }),
  );
  assert.equal(start.status, 200);
  const { url } = await start.json();
  const params = new URL(url).searchParams;
  const callback = new URL(params.get('redirect_uri'));
  callback.searchParams.set('state', params.get('state'));
  callback.searchParams.set('code', 'admin');
  const response = await auth.handler(
    new Request(callback, {
      headers: { cookie: cookies(start) },
    }),
  );
  const headers = new Headers({ cookie: cookies(response) });
  const { isAdmin } = await import('../src/lib/auth.ts?restarted');
  assert.equal(await isAdmin(headers), true);
  const session = response.headers
    .getSetCookie()
    .find((value) => value.includes('.session_data='));
  assert.match(session, /; Secure/i);
  assert.match(session, /; HttpOnly/i);

  process.env.ADMIN_GITHUB_IDS = '123';
  const changed = await import('../src/lib/auth.ts?removed');
  assert.equal(await changed.isAdmin(headers), false);

  t.mock.timers.enable({ apis: ['Date'], now: Date.now() });
  t.mock.timers.tick(61 * 60 * 1000);
  assert.equal(await isAdmin(headers), false);
});
