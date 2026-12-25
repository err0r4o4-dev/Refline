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
    <section className="sign-in-story" aria-label={t('login.about')}>
      <BranchArt/>
      <div className="sign-in-tagline"><p>{t('login.tagline1')} <em>{t('login.tagline2')}</em></p><p>{t('login.tagline3')}</p></div>
    </section>
    <section className="sign-in-panel" aria-labelledby="login-title">
      <div className="sign-in-actions"><LocaleToggle/><LocalThemeToggle/></div>
      <div>
        <h1 id="login-title">{t('login.title')}</h1>
        <p className="foundation-description">{t('login.description')}</p>
        {message && <p className="form-error" role="alert">{message}</p>}
        <form action={`${appOrigin}/api/v1/auth/github`} method="get">
          <input type="hidden" name="return_to" value={destination}/>
          <button className="primary-button" type="submit"><Icon name="github"/>{t('login.continue')}</button>
        </form>
        <p className="item-meta">{t('login.newUser')}</p>
      </div>
    </section>
  </main>;
}

function BranchArt() {
  return <svg className="branch-art" viewBox="0 0 660 350" aria-hidden="true">
    <path className="art-main" d="M8 180H133C175 180 170 118 220 118H470C520 118 505 180 547 180H653"/>
    <path className="art-branch" d="M133 180C175 180 170 266 220 266H455C510 266 500 180 547 180"/>
    <path className="art-pin" d="M231 70V118M354 224V266M413 266V306"/>
    {[[133,180],[280,118],[425,118],[547,180],[257,266],[354,266]].map(([x,y])=><circle key={`${x}-${y}`} cx={x} cy={y} r="10"/>)}
    <g><rect x="180" y="35" width="102" height="35" rx="7"/><text x="231" y="58">main</text></g>
    <g><rect x="297" y="190" width="114" height="34" rx="7"/><text x="354" y="212">REF-024</text></g>
    <g><rect x="303" y="306" width="205" height="34" rx="7"/><text x="405" y="328">feat/github-auth</text></g>
  </svg>;
}
