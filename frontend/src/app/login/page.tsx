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
      <span className="foundation-brand"><Image src="/refline-mark.svg" alt="" width={24} height={24}/><span className="brand-text">refline</span></span>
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
  return <svg className="sign-in-horizon" viewBox="0 0 1600 260" preserveAspectRatio="xMidYMin slice" aria-hidden="true" focusable="false">
    <g data-tone="merged"><path className="lane" d="M150 34V106Q150 120 164 120H436Q450 120 450 106V34"/><text x="170" y="108">chore/project-setup</text></g>
    <g data-tone="merged"><path className="lane" d="M560 34V176Q560 190 574 190H866Q880 190 880 176V34"/><text x="580" y="178">feature/email-auth</text></g>
    <g data-tone="open"><path className="lane" d="M980 34V116Q980 130 994 130H1230"/><text x="1000" y="118">feature/google-auth</text><circle className="stop" cx="1230" cy="130" r="6"/><circle className="stop-solid" cx="1230" cy="130" r="2.6"/></g>
    <g data-tone="branch"><path className="lane" d="M1330 34V186Q1330 200 1344 200H1500"/><text x="1350" y="188">fix/tokens</text><circle className="stop" cx="1500" cy="200" r="6"/></g>
    <path className="main-line" d="M0 34H1600"/>
    <g data-tone="merged"><circle className="stop-solid" cx="450" cy="34" r="5"/><circle className="stop-solid" cx="880" cy="34" r="5"/></g>
  </svg>;
}
