'use client';

import Link from 'next/link';
import { APIError } from '@/features/auth/api';
import { msg } from '@/lib/i18n/locale';
import { useT } from '@/lib/i18n/provider';
import { pageDestination,signInPath } from '@/lib/return-path';

// The current board or My Tasks page, with its filters.
function currentPage() {
  if (typeof window==='undefined') return null;
  return pageDestination(window.location.pathname,new URLSearchParams(window.location.search));
}

// Shows the failure with its recovery: signing in again for 401, or an optional retry for everything else.
export function RequestError({error,onRetry}:{error?:Error|null;onRetry?:()=>void}) {
  const t=useT();
  if (!error) return null;
  const expired=error instanceof APIError && error.status===401;
  return <div role="alert" className="request-error">
    <p className="form-error">{msg(t,error.message)}</p>
    {expired && <Link className="primary-button" href={signInPath(currentPage(),true)}>{t('common.signIn')}</Link>}
    {!expired && onRetry && <button type="button" className="secondary-button" onClick={onRetry}>{t('common.retry')}</button>}
  </div>;
}
