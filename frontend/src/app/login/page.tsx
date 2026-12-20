import Image from 'next/image';
import { Icon } from '@/components/icon';
import { LocalThemeToggle } from '@/components/theme-toggle';
import { readServerConfig } from '@/lib/server-config';

const errorMessages=new Map([
  ['oauth_denied','GitHub sign-in was cancelled. You can try again.'],
  ['oauth_expired','Your sign-in request is invalid or has expired. Please try again.'],
  ['oauth_failed','GitHub sign-in is temporarily unavailable. Please try again shortly.'],
]);

export default async function Login({searchParams}:{searchParams:Promise<{error?:string|string[]}>}) {
  const {error}=await searchParams;
  const message=typeof error==='string'?errorMessages.get(error):undefined;
  // The OAuth cookie must be set on the host that GitHub redirects back to.
  const {appOrigin}=readServerConfig(process.env);
  return <main className="sign-in">
    <section className="sign-in-story" aria-label="About Refline">
      <div className="sidebar-brand"><Image src="/refline-mark.svg" alt="" width={26} height={26} priority/><span>refline</span></div>
      <BranchArt/>
      <div className="sign-in-tagline"><p>From task to <em>branch.</em></p><p>Keep your code connected to your work.</p></div>
    </section>
    <section className="sign-in-panel" aria-labelledby="login-title">
      <LocalThemeToggle/>
      <div>
        <h1 id="login-title">Welcome back</h1>
        <p className="foundation-description">Sign in to your Refline workspace.</p>
        {message && <p className="form-error" role="alert">{message}</p>}
        <form action={`${appOrigin}/api/v1/auth/github`} method="get">
          <input type="hidden" name="return_to" value="/workspaces"/>
          <button className="primary-button" type="submit"><Icon name="github"/>Continue with GitHub</button>
        </form>
        <p className="item-meta">New to Refline? Your account is created the first time you sign in with GitHub.</p>
      </div>
    </section>
  </main>;
}

function BranchArt() {
  return <svg className="branch-art" viewBox="0 0 640 330" aria-hidden="true">
    <path className="art-main" d="M10 170H130C175 170 165 110 215 110H430C480 110 470 170 515 170H630"/>
    <path className="art-branch" d="M130 170C175 170 165 260 215 260H430C480 260 470 170 515 170"/>
    <path className="art-pin" d="M220 62V110M345 218V260M395 260V290"/>
    {[[130,170],[270,110],[400,110],[515,170],[245,260],[345,260]].map(([x,y])=><circle key={`${x}-${y}`} cx={x} cy={y} r="9"/>)}
    <g><rect x="165" y="24" width="110" height="40" rx="8"/><text x="220" y="50">main</text></g>
    <g><rect x="285" y="180" width="120" height="40" rx="8"/><text x="345" y="206">REF-024</text></g>
    <g><rect x="270" y="288" width="250" height="40" rx="8"/><text x="395" y="314">feature/024-google-auth</text></g>
  </svg>;
}
