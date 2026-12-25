import { betterAuth } from 'better-auth';

const sessionLifetime = 60 * 60;

const adminIds = new Set(
  (process.env.ADMIN_GITHUB_IDS ?? '')
    .split(',')
    .map((id) => id.trim())
    .filter((id) => /^[1-9]\d*$/.test(id)),
);

function createAuth() {
  const clientId = process.env.GITHUB_CLIENT_ID;
  const clientSecret = process.env.GITHUB_CLIENT_SECRET;
  if (
    !clientId ||
    !clientSecret ||
    !process.env.BETTER_AUTH_URL ||
    !process.env.BETTER_AUTH_SECRET ||
    process.env.BETTER_AUTH_SECRET.length < 32 ||
    adminIds.size === 0
  ) {
    return null;
  }

  return betterAuth({
    onAPIError: { errorURL: '/login' },
    socialProviders: {
      github: {
        clientId,
        clientSecret,
        mapProfileToUser: (profile) => ({ githubId: String(profile.id) }),
      },
    },
    user: {
      additionalFields: { githubId: { type: 'string', required: true } },
      validateUserInfo({ source, user }) {
        const id = source.oauth?.profile?.id;
        if (
          source.oauth?.providerId !== 'github' ||
          !Number.isSafeInteger(id) ||
          !adminIds.has(String(id)) ||
          user.githubId !== String(id)
        ) {
          return { error: 'access_denied' };
        }
      },
    },
    account: {
      accountLinking: { enabled: false },
      storeAccountCookie: false,
    },
    session: {
      expiresIn: sessionLifetime,
      disableSessionRefresh: true,
      cookieCache: {
        enabled: true,
        strategy: 'jwe',
        maxAge: sessionLifetime,
        refreshCache: false,
      },
    },
  });
}

export const auth = createAuth();

export async function isAdmin(headers: Headers) {
  const session = await auth?.api.getSession({ headers });
  return !!session && adminIds.has(session.user.githubId);
}
