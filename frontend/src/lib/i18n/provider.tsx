'use client';

import { useRouter } from 'next/navigation';
import { createContext,useCallback,useContext,useMemo,useState,type ReactNode } from 'react';
import { defaultLocale,htmlLang,localeCookie,translator,type Locale,type Translate } from './locale';

type LocaleState={locale:Locale;setLocale:(locale:Locale)=>void};
// Without a provider (isolated component tests) everything renders in English.
const LocaleContext=createContext<LocaleState>({locale:defaultLocale,setLocale:()=>{}});

export function LocaleProvider({initial,children}:{initial:Locale;children:ReactNode}) {
  const [locale,setCurrent]=useState(initial);
  const router=useRouter();
  const setLocale=useCallback((next:Locale)=>{
    setCurrent(next);
    document.cookie=`${localeCookie}=${next}; path=/; max-age=31536000; samesite=lax`;
    document.documentElement.lang=htmlLang[next];
    // Server-rendered pages (sign-in) read the cookie, so they must render again.
    router.refresh();
  },[router]);
  const value=useMemo(()=>({locale,setLocale}),[locale,setLocale]);
  return <LocaleContext.Provider value={value}>{children}</LocaleContext.Provider>;
}

export function useLocale():LocaleState { return useContext(LocaleContext); }

export function useT():Translate {
  const {locale}=useLocale();
  return useMemo(()=>translator(locale),[locale]);
}
