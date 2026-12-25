// Loaded only in Playwright's server. Let Better Auth handle state, the
// callback and cookies, replacing only GitHub's external HTTP responses.
const fetch = globalThis.fetch;

globalThis.fetch = async (input, init) => {
  const url = new URL(input instanceof Request ? input.url : input);
  if (url.href === 'https://github.com/login/oauth/access_token') {
    const body = new URLSearchParams(await new Request(input, init).text());
    return Response.json({
      token_type: 'bearer',
      access_token: body.get('code'),
    });
  }
  if (url.hostname !== 'api.github.com') return fetch(input, init);

  const token = new Request(input, init).headers.get('authorization');
  const id = token === 'Bearer admin' ? 456 : 45;
  const email = `user-${id}@example.com`;
  if (url.pathname === '/user') {
    return Response.json({ id, login: 'same-name', email: null });
  }
  if (url.pathname === '/user/emails') {
    return Response.json([{ email, primary: true, verified: true }]);
  }
  throw new Error(
    `Unexpected GitHub request in browser tests: ${url.pathname}`,
  );
};
