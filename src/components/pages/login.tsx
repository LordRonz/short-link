'use client';

import Image from 'next/image';
import { useState } from 'react';
import { FaGithub } from 'react-icons/fa';

import Button from '@/components/buttons/Button';
import ArrowLink from '@/components/links/ArrowLink';
import { authClient } from '@/lib/auth-client';
import shouko from '~/images/nishimiya_shouko.jpg';

type LoginProps = {
  enabled: boolean;
  callbackURL: string;
  errorCallbackURL: string;
  failed: boolean;
};

export default function Login({
  enabled,
  callbackURL,
  errorCallbackURL,
  failed,
}: LoginProps) {
  const [pending, setPending] = useState(false);
  const [showError, setShowError] = useState(failed);

  const signIn = async () => {
    setPending(true);
    setShowError(false);
    try {
      const { data } = await authClient.signIn.social({
        provider: 'github',
        callbackURL,
        errorCallbackURL,
      });
      if (data?.redirect) return;
    } catch {
      // Keep the button available for retry after a network error.
    }
    setShowError(true);
    setPending(false);
  };

  return (
    <section className='bg-black text-primary-50'>
      <div className='layout flex flex-col justify-center items-center min-h-screen text-center gap-y-10'>
        <div>
          <h1 className='text-4xl text-primary-300 mb-4'>Login</h1>
          <Image
            src={shouko}
            alt='Shouko Nishimiya'
            width={100}
            height={100}
            className='mx-auto'
          />
        </div>
        <div className='space-y-4'>
          <p>Only approved GitHub accounts can create links.</p>
          <Button
            variant='light'
            className='gap-3'
            onClick={signIn}
            isLoading={pending}
            disabled={!enabled}
          >
            <FaGithub aria-hidden size={20} />
            Continue with GitHub
          </Button>
          {!enabled && (
            <p>Login is unavailable until GitHub sign-in is configured.</p>
          )}
          {showError && (
            <p role='alert'>
              Sign-in failed. Try again with an approved GitHub account.
            </p>
          )}
        </div>
        <p className='text-xl text-primary-200'>
          <ArrowLink href='/' openNewTab={false} direction='left'>
            Back To Home
          </ArrowLink>
        </p>
      </div>
    </section>
  );
}
