import type { IConfig } from 'next-sitemap';

module.exports = {
  siteUrl: 'https://go.aaronct.dev',
  generateRobotsTxt: true,
  robotsTxtOptions: {
    policies: [{ userAgent: '*', allow: '/' }],
  },
} satisfies IConfig;
