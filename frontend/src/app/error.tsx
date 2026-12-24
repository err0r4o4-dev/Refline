'use client';

import Link from 'next/link';
import { useT } from '@/lib/i18n/provider';

// The error itself is never shown, because it can hold technical details.
export default function ErrorPage({retry}:{error:unknown;retry:()=>void}) {
  const t=useT();
  return <main className="foundation"><section className="foundation-panel" role="alert"><h1 className="screen-title">{t('errorPage.title')}</h1><p className="foundation-description">{t('errorPage.body')}</p>
    <div className="dialog-actions"><Link className="secondary-button" href="/workspaces">{t('notFound.back')}</Link><button type="button" className="primary-button" onClick={retry}>{t('common.retry')}</button></div>
  </section></main>;
}
