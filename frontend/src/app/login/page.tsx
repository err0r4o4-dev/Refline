import Image from 'next/image';
import { Icon } from '@/components/icon';
import { LocaleToggle } from '@/components/locale-toggle';
import { LocalThemeToggle } from '@/components/theme-toggle';
import type { MessageKey } from '@/lib/i18n/messages/en';
import { getT } from '@/lib/i18n/server';
import { hasSession } from '@/lib/load-profile';
import { redirect } from 'next/navigation';
import { returnPath } from '@/lib/return-path';
import { readServerConfig } from '@/lib/server-config';

const errorKeys=new Map<string,MessageKey>([
  ['oauth_denied','login.error.oauth_denied'],
  ['oauth_expired','login.error.oauth_expired'],
  ['oauth_failed','login.error.oauth_failed'],
]);

export default async function Login({searchParams}:{searchParams:Promise<{error?:string|string[];reauthorize?:string|string[];return_to?:string|string[]}>}) {
  const {error,reauthorize,return_to}=await searchParams;
  const destination=returnPath(return_to)??'/workspaces';
  const errorKey=typeof error==='string'?errorKeys.get(error):undefined;
  // The session can outlive the GitHub authorization, so someone who comes to renew it must reach the button.
  if (!errorKey && !reauthorize && await hasSession()) redirect(destination);
  const {t}=await getT();
  const message=errorKey&&t(errorKey);
  // The OAuth cookie must be set on the host that GitHub redirects back to.
  const {appOrigin}=readServerConfig(process.env);
  return <main className="sign-in">
    <header className="sign-in-header">
      <span className="foundation-brand"><Image src="/refline-mark.svg" alt="" width={26} height={26}/><span className="brand-text">refline</span></span>
      <div className="sign-in-actions"><LocaleToggle/><LocalThemeToggle/></div>
    </header>
    <section className="sign-in-panel" aria-labelledby="login-title">
      <div>
        <h1 id="login-title">{t('login.tagline1')} {t('login.tagline2')}</h1>
        <p className="foundation-description">{t('login.description')}</p>
        {message && <p className="form-error" role="alert">{message}</p>}
        <form action={`${appOrigin}/api/v1/auth/github`} method="get">
          <input type="hidden" name="return_to" value={destination}/>
          <button className="primary-button" type="submit"><Icon name="github"/>{t('login.continue')}</button>
        </form>
        <p className="item-meta">{t('login.newUser')}</p>
      </div>
    </section>
    <BranchArt/>
  </main>;
}

function BranchArt() {
  return <svg className="sign-in-horizon" viewBox="0 0 1600 230" preserveAspectRatio="xMidYMin slice" aria-hidden="true" focusable="false">
    <path className="main-line" d="M0 28H1600"/>
    <g data-tone="merged"><path className="lane" d="M150 28V105Q150 118 163 118H437Q450 118 450 105V28"/><circle className="stop-solid" cx="450" cy="28" r="6"/></g>
    <g data-tone="merged"><path className="lane" d="M560 28V160Q560 173 573 173H867Q880 173 880 160V28"/><circle className="stop-solid" cx="880" cy="28" r="6"/></g>
    <g data-tone="open"><path className="lane" d="M980 28V110Q980 123 993 123H1230"/><circle className="stop" cx="1230" cy="123" r="7"/><circle className="stop-solid" cx="1230" cy="123" r="3"/></g>
    <g data-tone="branch"><path className="lane" d="M1330 28V166Q1330 179 1343 179H1500"/><circle className="stop" cx="1500" cy="179" r="6"/></g>
  </svg>;
}
