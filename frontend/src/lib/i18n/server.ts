import { cookies } from 'next/headers';
import { localeCookie,parseLocale,translator,type Locale,type Translate } from './locale';

// Outside a request (unit tests) there is no cookie store, so fall back to the default language.
export async function readLocale():Promise<Locale> {
  try { return parseLocale((await cookies()).get(localeCookie)?.value); }
  catch { return parseLocale(undefined); }
}

export async function getT():Promise<{locale:Locale;t:Translate}> {
  const locale=await readLocale();
  return {locale,t:translator(locale)};
}
