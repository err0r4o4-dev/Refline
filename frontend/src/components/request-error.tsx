'use client';

import Link from 'next/link';
import { APIError,signInAgain } from '@/features/auth/api';
import { msg } from '@/lib/i18n/locale';
import { useT } from '@/lib/i18n/provider';

// Shows the failure with its recovery: signing in again for 401, or an optional retry for everything else.
export function RequestError({error,onRetry}:{error?:Error|null;onRetry?:()=>void}) {
  const t=useT();
  if (!error) return null;
  const expired=error instanceof APIError && error.status===401;
  return <div role="alert" className="request-error">
    <p className="form-error">{msg(t,error.message)}</p>
    {expired && <Link className="primary-button" href={signInAgain}>{t('common.signIn')}</Link>}
    {!expired && onRetry && <button type="button" className="secondary-button" onClick={onRetry}>{t('common.retry')}</button>}
  </div>;
}
