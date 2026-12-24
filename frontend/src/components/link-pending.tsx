'use client';

import { useLinkStatus } from 'next/link';

// Place inside a next/link. It is always rendered, so its space is reserved and the link does not move.
export function LinkPending() {
  const {pending}=useLinkStatus();
  return <span className="button-spinner link-pending" aria-hidden="true" data-pending={pending||undefined}/>;
}
