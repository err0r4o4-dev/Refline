import { useMemo,useSyncExternalStore } from 'react';
import { translate,type Locale } from '@/lib/i18n/locale';

export type LastOpened={id:string;at:number};
const key=(userId:string)=>`refline:last-workspace:${userId}`;
const subscribe=()=>()=>{};

// The API does not record visits, so this browser remembers the last workspace for each user.
export function recordOpened(userId:string,id:string) {
  try {localStorage.setItem(key(userId),JSON.stringify({id,at:Date.now()}));} catch { /* Storage can be blocked. The list works without it. */ }
}

export function parseLastOpened(raw:string|null):LastOpened|null {
  try {
    const value:unknown=JSON.parse(raw??'null');
    if(typeof value!=='object'||value===null||!('id' in value)||!('at' in value))return null;
    return typeof value.id==='string'&&typeof value.at==='number'&&Number.isFinite(value.at)?{id:value.id,at:value.at}:null;
  } catch {return null;}
}

export function useLastOpened(userId:string):LastOpened|null {
  const raw=useSyncExternalStore(subscribe,()=>{try {return localStorage.getItem(key(userId));} catch {return null;}},()=>null);
  return useMemo(()=>parseLastOpened(raw),[raw]);
}

export function timeAgo(at:number,now=Date.now(),locale:Locale='en'):string {
  const relative=new Intl.RelativeTimeFormat(locale,{numeric:'auto'});
  const minutes=Math.max(0,Math.floor((now-at)/60000));
  if(minutes<1)return translate(locale,'time.justNow');
  if(minutes<60)return relative.format(-minutes,'minute');
  if(minutes<1440)return relative.format(-Math.floor(minutes/60),'hour');
  return relative.format(-Math.floor(minutes/1440),'day');
}
