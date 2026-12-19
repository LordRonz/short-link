import type { NextConfig } from 'next';

export default {
  images: {
    remotePatterns: [{ protocol: 'https', hostname: 'icons.duckduckgo.com' }],
  },
  reactStrictMode: true,
} satisfies NextConfig;
