'use client';

import { useLinkStatus } from 'next/link';
import { useEffect,useSyncExternalStore } from 'react';
import { useT } from '@/lib/i18n/provider';

// A fast page change needs no announcement.
const announceAfter=500;
let slow=false;
const listeners=new Set<()=>void>();
function setSlow(value:boolean) {if(slow!==value){slow=value;listeners.forEach(listener=>listener());}}
function subscribe(listener:()=>void) {listeners.add(listener);return ()=>{listeners.delete(listener);};}

// Place inside a next/link. It is always rendered, so its space is reserved and the link does not move.
export function LinkPending() {
  const {pending}=useLinkStatus();
  useEffect(()=>{
    if(!pending)return;
    const timer=setTimeout(()=>setSlow(true),announceAfter);
    return ()=>{clearTimeout(timer);setSlow(false);};
  },[pending]);
  return <span className="button-spinner link-pending" aria-hidden="true" data-pending={pending||undefined}/>;
}

// Tells screen readers about the pending link. It stays outside the link, whose name must not change, and an open modal
// dialog needs its own, because everything behind the dialog is silent.
export function NavigationStatus() {
  const t=useT();
  const loading=useSyncExternalStore(subscribe,()=>slow,()=>false);
  return <span role="status" className="visually-hidden navigation-status">{loading?t('nav.loadingPage'):''}</span>;
}
