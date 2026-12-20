'use client';

import { useLocale,useT } from '@/lib/i18n/provider';
import type { Locale } from '@/lib/i18n/locale';

// Shows the language it switches to, written in that language, so it stays readable to someone who cannot read the current one.
export function LocaleToggle() {
  const {locale,setLocale}=useLocale();
  const t=useT();
  const target:Locale=locale==='en'?'th':'en';
  const label=t('locale.switchTo',{language:t(`locale.name.${target}`)});
  return <button type="button" className="icon-button locale-toggle" lang={target} title={label} aria-label={label} onClick={()=>setLocale(target)}>{target.toUpperCase()}</button>;
}
