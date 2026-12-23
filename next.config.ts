import type { NextConfig } from 'next';

export default {
  experimental: { goRoutes: true },
  images: {
    remotePatterns: [{ protocol: 'https', hostname: 'icons.duckduckgo.com' }],
  },
  reactStrictMode: true,
} satisfies NextConfig;
