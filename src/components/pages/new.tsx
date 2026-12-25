'use client';

import type { AxiosError } from 'axios';
import axios from 'axios';
import Image from 'next/image';
import React, { useState } from 'react';
import toast, { Toaster } from 'react-hot-toast';

import Button from '@/components/buttons/Button';
import ArrowLink from '@/components/links/ArrowLink';
import { authClient } from '@/lib/auth-client';
import shouko from '~/images/nishimiya_shouko.jpg';

const toastStyle = { background: '#333', color: '#eee' };
const inputClassName =
  'mt-1.5 block w-full rounded-lg border border-primary-300 bg-gray-900 px-3 py-2.5 text-base placeholder:text-gray-400 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary-100';

export const NewLinkPage = ({ paramSlug = '' }: { paramSlug?: string }) => {
  const [slug, setSlug] = useState<string>(paramSlug);
  const [link, setLink] = useState<string>('');
  const [signingOut, setSigningOut] = useState(false);

  const signOut = async () => {
    setSigningOut(true);
    try {
      const { error } = await authClient.signOut();
      if (error) throw error;
      window.location.replace('/login');
    } catch {
      toast.error('Could not sign out. Please try again.');
      setSigningOut(false);
    }
  };

  const handleSubmit = (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();

    toast.promise(
      axios.post('/api/new', {
        slug,
        link,
      }),
      {
        loading: 'Loading...',
        success: () => {
          return 'Success !, new link created!';
        },
        error: (err: Error | AxiosError<{ message: string }>) => {
          if (axios.isAxiosError(err)) {
            if (err.response?.status === 401) {
              window.location.replace(
                `/login?slug=${encodeURIComponent(slug)}`,
              );
              return 'Your session expired. Please sign in again.';
            }
            return err.response?.data.message ?? err.message;
          }
          return 'Failed to create new link!';
        },
      },
    );
  };

  const handleSlugChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    e.preventDefault();
    setSlug(e.target.value);
  };

  const handleLinkChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    e.preventDefault();
    setLink(e.target.value);
  };

  return (
    <>
      <section className='bg-black text-primary-50'>
        <div className='layout flex min-h-dvh flex-col items-center justify-center gap-8 py-6'>
          <div>
            <h1 className='text-4xl text-primary-300 mb-4'>New Link</h1>
            <Image
              src={shouko}
              alt='Shouko Nishimiya'
              width={100}
              height={100}
              loading='eager'
              className='mx-auto rounded-xl'
            />
          </div>
          <form className='w-full max-w-sm space-y-5' onSubmit={handleSubmit}>
            <label className='block' htmlFor='slug'>
              Slug
              <input
                type='text'
                id='slug'
                name='slug'
                placeholder='my-link'
                autoCapitalize='none'
                spellCheck={false}
                className={inputClassName}
                onChange={handleSlugChange}
                defaultValue={slug}
              />
            </label>
            <label className='block' htmlFor='link'>
              Link
              <input
                type='text'
                inputMode='url'
                id='link'
                name='link'
                placeholder='https://example.com'
                autoCapitalize='none'
                spellCheck={false}
                className={inputClassName}
                onChange={handleLinkChange}
              />
            </label>
            <Button type='submit' className='w-full justify-center'>
              Shorten!
            </Button>
          </form>

          <div className='flex flex-wrap items-center justify-center gap-x-6 gap-y-3 text-primary-200'>
            <ArrowLink href='/' openNewTab={false} direction='left'>
              Back To Home
            </ArrowLink>
            <Button variant='outline' isLoading={signingOut} onClick={signOut}>
              Sign out
            </Button>
          </div>
        </div>
      </section>
      <Toaster
        toastOptions={{
          style: toastStyle,
          loading: {
            iconTheme: {
              primary: '#eb2754',
              secondary: 'black',
            },
          },
        }}
      />
    </>
  );
};

export default NewLinkPage;
