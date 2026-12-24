import Link from 'next/link';
import { getT } from '@/lib/i18n/server';

export default async function NotFound() {
  const {t}=await getT();
  return <main className="foundation"><section className="foundation-panel"><h1 className="screen-title">{t('notFound.title')}</h1><p className="foundation-description">{t('notFound.body')}</p><Link className="primary-button" href="/workspaces">{t('notFound.back')}</Link></section></main>;
}
