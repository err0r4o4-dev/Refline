import Link from 'next/link';
import { APIError } from '@/features/auth/api';

// Shows the failure with its recovery: signing in again for 401, or an optional retry for everything else.
export function RequestError({error,onRetry}:{error?:Error|null;onRetry?:()=>void}) {
  if (!error) return null;
  const expired=error instanceof APIError && error.status===401;
  return <div role="alert" className="request-error">
    <p className="form-error">{error.message}</p>
    {expired && <Link className="primary-button" href="/login">Sign in</Link>}
    {!expired && onRetry && <button type="button" className="secondary-button" onClick={onRetry}>Retry</button>}
  </div>;
}
