import type { Metadata } from 'next';
import type { ReactNode } from 'react';
import './globals.css';
import { htmlLang } from '@/lib/i18n/locale';
import { readLocale } from '@/lib/i18n/server';
import { Providers } from './providers';

export const metadata: Metadata = {
  title: 'Refline',
  description: 'Developer workspace foundation',
  icons: { icon: '/refline-mark.svg' },
};

export default async function RootLayout({ children }: Readonly<{ children: ReactNode }>) {
  const locale = await readLocale();
  return (
    <html lang={htmlLang[locale]} suppressHydrationWarning>
      <body><Providers locale={locale}>{children}</Providers></body>
    </html>
  );
}
