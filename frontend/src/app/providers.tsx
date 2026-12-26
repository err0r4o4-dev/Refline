'use client';

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { ThemeProvider } from 'next-themes';
import { useState, type ReactNode } from 'react';
import { Toaster } from '@/components/toast';
import { LocaleProvider } from '@/lib/i18n/provider';
import type { Locale } from '@/lib/i18n/locale';
import { queryDefaults } from '@/lib/rate-limit';

export function Providers({locale,children}:{locale:Locale;children:ReactNode}) {
  const [client]=useState(()=>new QueryClient({defaultOptions:{queries:queryDefaults}}));
  return <ThemeProvider attribute="data-theme" defaultTheme="system" enableSystem><LocaleProvider initial={locale}><QueryClientProvider client={client}>{children}</QueryClientProvider><Toaster/></LocaleProvider></ThemeProvider>;
}
