![[nextjs-starter]](https://socialify.git.ci/LordRonz/short-link/image?description=1&font=Source%20Code%20Pro&forks=1&issues=1&language=1&name=1&owner=1&pattern=Circuit%20Board&pulls=1&stargazers=1&theme=Dark)

[![Lint](https://github.com/LordRonz/short-link/actions/workflows/lint.yml/badge.svg?branch=main)](https://github.com/LordRonz/short-link/actions/workflows/lint.yml)
![GitHub branch checks state](https://img.shields.io/github/checks-status/lordronz/short-link/main)
![Lines of code](https://img.shields.io/tokei/lines/github/lordronz/short-link)
[![Language grade: JavaScript](https://img.shields.io/lgtm/grade/javascript/github/LordRonz/short-link.svg?logo=lgtm&logoWidth=18)](https://lgtm.com/projects/g/LordRonz/short-link/context:javascript)
![vercel status](https://img.shields.io/github/deployments/lordronz/short-link/production?logo=vercel&label=vercel)
[![Depfu](https://badges.depfu.com/badges/69ce5314c9854454048e94ee1db61a73/count.svg)](https://depfu.com/github/LordRonz/short-link?project_id=33102)

This is a [Next.js](https://nextjs.org/) project bootstrapped with [`create-next-app`](https://github.com/vercel/next.js/tree/canary/packages/create-next-app).

## Getting Started

Use Node.js 24 LTS (`nvm use`), Yarn Classic 1.22.22, and Go 1.24 or newer. Install dependencies
with `yarn install --frozen-lockfile`, and configure the values in `.env.example`.

Short links run through [Next.js Go Proxy](https://nextjs.org/docs/app/api-reference/file-conventions/proxy-go)
in `src/proxy.go`. Keep Turbopack and `experimental.goRoutes` enabled. Go resolves
the proxy SDK from the installed Next.js package. The API routes remain in TypeScript.

The proxy caches destinations in memory for 60 seconds and in shared KV
for 300 seconds. Cache misses fall back to Notion. It reads `KV_REST_API_URL`, `KV_REST_API_TOKEN`,
`NEXT_PUBLIC_NOTION_LINK_DATABASE_ID` and `NOTION_INTEGRATION_SECRET` at runtime.
On Vercel the proxy flushes the redirect before updating Notion and waits for
writes to finish before returning. Self-hosted production runs these writes
in the background, so stopping the worker can interrupt pending updates.
Development skips writes, and `CI=true` bypasses redirects for browser tests.
Run `go test -race ./src/...` to check the proxy against local HTTP fixtures.

The dependencies target their latest stable releases, including TypeScript 7.
Oxlint and Oxfmt handle linting and formatting. Node types follow the Node 24
runtime. Tailwind 4 requires modern browsers (Safari 16.4+,
Chrome 111+, Firefox 128+).

Notion uses the 2026-03-11 API. Keep the existing database IDs; the app discovers
the single data source inside each database. Databases with multiple data
sources need an explicit selection before they can be used.

## Admin sign-in

Only approved GitHub accounts can open `/new` or post to `/api/new`. Public
redirects and link details work without sign-in. Better Auth uses encrypted
HTTP-only cookies and requires no auth database.

1. Set `BETTER_AUTH_URL` to the site's origin, e.g. `http://localhost:3000`
   locally and the canonical HTTPS origin in production.
2. [Register a GitHub OAuth app](https://github.com/settings/applications/new)
   for each environment. Use the origin as the homepage and append
   `/api/auth/callback/github` for the authorization callback URL.
   Set `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET` on the server.
3. Generate a separate `BETTER_AUTH_SECRET` per environment with
   `openssl rand -base64 32`. Keep it stable across server instances.
4. Run `gh api user --jq .id` as the intended admin. Set `ADMIN_GITHUB_IDS`
   to the numeric ID or a comma-separated list of IDs. An empty list disables
   login. Restart or redeploy after changing the environment.

Sessions expire after one hour. Sign-out clears the browser's cookies.
To remove access, remove the ID and redeploy. Every protected request checks
the current list. To invalidate all sessions, rotate `BETTER_AUTH_SECRET`
across all instances. Individual sessions cannot be revoked centrally.

## Tests

Validate changes with `yarn lint:strict`, `yarn tsc`, `yarn test`, and `yarn build`.
Install the browser once with `yarn playwright install --no-shell chromium`, then run
`yarn test:e2e`. Playwright builds and starts the app automatically, using
test-only GitHub and Notion responses and credentials so the suite needs no live services.
Use `yarn test:e2e:ui` for interactive testing and `yarn test:e2e:report` to view
the HTML report. Failed tests retain traces and screenshots.

First, run the development server:

```bash
npm run dev
# or
yarn dev
```

Open [http://localhost:3000](http://localhost:3000) with your browser to see the result.

You can start editing the page by modifying `pages/index.tsx`. The page auto-updates as you edit the file.

[API routes](https://nextjs.org/docs/api-routes/introduction) can be accessed on [http://localhost:3000/api/hello](http://localhost:3000/api/hello). This endpoint can be edited in `pages/api/hello.ts`.

The `pages/api` directory is mapped to `/api/*`. Files in this directory are treated as [API routes](https://nextjs.org/docs/api-routes/introduction) instead of React pages.

## Learn More

To learn more about Next.js, take a look at the following resources:

- [Next.js Documentation](https://nextjs.org/docs) - learn about Next.js features and API.
- [Learn Next.js](https://nextjs.org/learn) - an interactive Next.js tutorial.

You can check out [the Next.js GitHub repository](https://github.com/vercel/next.js/) - your feedback and contributions are welcome!

## Deploy on Vercel

The easiest way to deploy your Next.js app is to use the [Vercel Platform](https://vercel.com/new?utm_medium=default-template&filter=next.js&utm_source=create-next-app&utm_campaign=create-next-app-readme) from the creators of Next.js.

Check out our [Next.js deployment documentation](https://nextjs.org/docs/deployment) for more details.
