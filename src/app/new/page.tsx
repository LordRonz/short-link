import type { Metadata } from 'next';
import { headers } from 'next/headers';
import { redirect } from 'next/navigation';

import NewLinkPage from '@/components/pages/new';
import { isAdmin } from '@/lib/auth';
import { generateSeoMetadata } from '@/lib/generate-seo-metadata';

export const generateMetadata = (): Metadata => {
  return {
    ...generateSeoMetadata({ templateTitle: 'New Link' }),
  };
};

const Page = async ({
  searchParams,
}: {
  searchParams: Promise<{ slug?: string | string[] }>;
}) => {
  const { slug } = await searchParams;
  const paramSlug = typeof slug === 'string' ? slug : '';
  if (!(await isAdmin(await headers()))) {
    redirect(
      paramSlug ? `/login?slug=${encodeURIComponent(paramSlug)}` : '/login',
    );
  }

  return <NewLinkPage paramSlug={paramSlug} />;
};

export default Page;
