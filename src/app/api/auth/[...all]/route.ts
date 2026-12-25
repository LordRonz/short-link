import { auth } from '@/lib/auth';

// Only the GitHub callback may populate the session's GitHub ID. In particular,
// never expose the generic user update or account linking endpoints.
const routes = new Set([
  'POST /api/auth/sign-in/social',
  'GET /api/auth/callback/github',
  'POST /api/auth/sign-out',
]);

function handleAuth(request: Request) {
  if (!routes.has(`${request.method} ${new URL(request.url).pathname}`)) {
    return new Response(null, { status: 404 });
  }
  if (!auth) {
    return Response.json({ message: 'Login unavailable' }, { status: 503 });
  }
  return auth.handler(request);
}

export { handleAuth as GET, handleAuth as POST };
