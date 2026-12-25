import type { Metadata } from 'next';
import { headers } from 'next/headers';
import { redirect } from 'next/navigation';

import Login from '@/components/pages/login';
import { auth, isAdmin } from '@/lib/auth';
import { generateSeoMetadata } from '@/lib/generate-seo-metadata';

export const generateMetadata = (): Metadata => {
  return {
    ...generateSeoMetadata({ templateTitle: 'Login' }),
  };
};

const Page = async ({
  searchParams,
}: {
  searchParams: Promise<{
    slug?: string | string[];
    error?: string | string[];
  }>;
}) => {
  const { slug, error } = await searchParams;
  const query =
    typeof slug === 'string' && slug ? `?slug=${encodeURIComponent(slug)}` : '';
  const callbackURL = `/new${query}`;
  if (await isAdmin(await headers())) {
    redirect(callbackURL);
  }

  return (
    <Login
      enabled={!!auth}
      callbackURL={callbackURL}
      errorCallbackURL={`/login${query}`}
      failed={!!error}
    />
  );
};

export default Page;
