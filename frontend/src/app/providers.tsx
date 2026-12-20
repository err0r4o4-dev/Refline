'use client';

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { ThemeProvider } from 'next-themes';
import { useState, type ReactNode } from 'react';
import { LocaleProvider } from '@/lib/i18n/provider';
import type { Locale } from '@/lib/i18n/locale';

export function Providers({locale,children}:{locale:Locale;children:ReactNode}) {
  const [client]=useState(()=>new QueryClient({defaultOptions:{queries:{retry:false,staleTime:0}}}));
  return <ThemeProvider attribute="data-theme" defaultTheme="system" enableSystem><LocaleProvider initial={locale}><QueryClientProvider client={client}>{children}</QueryClientProvider></LocaleProvider></ThemeProvider>;
}
