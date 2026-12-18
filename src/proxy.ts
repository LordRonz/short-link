import { kv } from '@vercel/kv';
import type { NextFetchEvent, NextMiddleware, NextRequest } from 'next/server';
import { NextResponse } from 'next/server';

import { getUrlBySlug, incrementLinkCount, type Url } from '@/lib/notion';

const whitelist = [
  'favicons',
  'fonts',
  'images',
  'svg',
  '',
  'login',
  'new',
  'favicon',
  '_next',
  'favicon.ico',
  'api',
];

const isProd = process.env.NODE_ENV === 'production';

const memoryTtlMs = 60_000;
const memoryMaxEntries = 500;
const sharedTtlSeconds = 300;

const slugMap = new Map<string, { url: Url; expiresAt: number }>();
const pendingUrls = new Map<string, Promise<Url | undefined>>();

const getCachedUrl = (path: string) => {
  const entry = slugMap.get(path);
  if (!entry) return;

  slugMap.delete(path);
  if (Date.now() >= entry.expiresAt) return;

  // Keep recently used entries without extending their expiration.
  slugMap.set(path, entry);
  return entry.url;
};

const rememberUrl = (path: string, url: Url) => {
  if (slugMap.size >= memoryMaxEntries) {
    const oldest = slugMap.keys().next();
    if (!oldest.done) slugMap.delete(oldest.value);
  }
  slugMap.set(path, { url, expiresAt: Date.now() + memoryTtlMs });
};

const readSharedCache = async (path: string) => {
  try {
    return await kv.get<Url>(path);
  } catch {
    console.error('Redirect cache read failed');
    return null;
  }
};

const resolveUrl = async (path: string, event: NextFetchEvent) => {
  const cachedUrl = await readSharedCache(path);
  const url = cachedUrl ?? (await getUrlBySlug(path));

  if (url?.link) {
    rememberUrl(path, url);
    if (isProd && !cachedUrl) {
      event.waitUntil(
        (async () => {
          await kv.set(path, url, { ex: sharedTtlSeconds });
        })().catch(() => {
          console.error('Redirect cache write failed');
        }),
      );
    }
  }

  return url;
};

const proxy: NextMiddleware = async (
  req: NextRequest,
  event: NextFetchEvent,
) => {
  const path = req.nextUrl.pathname.split('/')[1];
  const baseUrl = req.nextUrl.clone();
  if (whitelist.includes(path) || process.env.CI || path.length > 128) {
    return;
  }
  let url = getCachedUrl(path);
  if (!url) {
    let pending = pendingUrls.get(path);
    if (!pending) {
      pending = resolveUrl(path, event).finally(() => pendingUrls.delete(path));
      pendingUrls.set(path, pending);
    }
    url = await pending;
  }

  /** Don't redirect if /:slug/detail */
  const isDetailPage = req.nextUrl.pathname.split('/')[2] === 'detail';
  if (isDetailPage) {
    return url?.link
      ? undefined
      : NextResponse.redirect(baseUrl.origin + '/new?slug=' + path);
  }

  if (url?.link) {
    if (isProd) {
      event.waitUntil(
        (async () => {
          await incrementLinkCount(url, url.slug);
        })().catch(() => {
          console.error('Redirect click count failed');
        }),
      );
    }

    const { search } = req.nextUrl;
    if (!search) return NextResponse.redirect(url.link);

    const destination = new URL(url.link);
    destination.search = destination.search
      ? destination.search + '&' + search.slice(1)
      : search;
    return NextResponse.redirect(destination);
  }

  return NextResponse.redirect(baseUrl.origin + '/new?slug=' + path);
};

export const config = {
  matcher: [
    /*
     * Match all request paths except for the ones starting with:
     * - api (API routes)
     * - _next/static (static files)
     * - _next/image (image optimization files)
     * - favicon.ico (favicon file)
     */
    '/((?!api|_next/static|_next/image|favicon.ico).*)',
  ],
};

export default proxy;
