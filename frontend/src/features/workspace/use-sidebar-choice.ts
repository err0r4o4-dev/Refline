'use client';

import { useSyncExternalStore } from 'react';
import { parseCollapsed,sidebarCookie } from './sidebar-choice';

const listeners=new Set<()=>void>();
const subscribe=(notify:()=>void)=>{listeners.add(notify);return ()=>{listeners.delete(notify);};};

function setCollapsed(collapsed:boolean) {
  document.cookie=`${sidebarCookie}=${collapsed?'collapsed':'open'}; path=/; max-age=31536000; samesite=lax`;
  listeners.forEach(notify=>notify());
}

// The browser can show a page again that was rendered before the last click, so the cookie wins over the prop.
export function useSidebarChoice(initial:boolean):[boolean,(collapsed:boolean)=>void] {
  const collapsed=useSyncExternalStore(subscribe,()=>{
    const stored=document.cookie.split('; ').find(cookie=>cookie.startsWith(sidebarCookie+'='))?.slice(sidebarCookie.length+1);
    return stored?parseCollapsed(stored):initial;
  },()=>initial);
  return [collapsed,setCollapsed];
}
