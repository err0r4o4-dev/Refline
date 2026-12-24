import Link from 'next/link';
import { getT } from '@/lib/i18n/server';

export async function Unavailable({limited}:{limited:boolean}) {
  const {t}=await getT();
  return <main className="foundation"><section className="foundation-panel"><h1 className="screen-title">{t('unavailable.title')}</h1><p className="foundation-description">{t(limited?'unavailable.limited':'unavailable.body')}</p><Link className="primary-button" href="/workspaces">{t('common.retry')}</Link></section></main>;
}
