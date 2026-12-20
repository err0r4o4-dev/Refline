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
      <BranchArt/>
      <div className="sign-in-tagline"><p>From task to <em>branch.</em></p><p>Keep your code connected to your work.</p></div>
    </section>
    <section className="sign-in-panel" aria-labelledby="login-title">
      <LocalThemeToggle/>
      <div>
        <h1 id="login-title">Welcome to Refline</h1>
        <p className="foundation-description">Sign in to your workspace with GitHub.</p>
        {message && <p className="form-error" role="alert">{message}</p>}
        <form action={`${appOrigin}/api/v1/auth/github`} method="get">
          <input type="hidden" name="return_to" value="/workspaces"/>
          <button className="primary-button" type="submit"><Icon name="github"/>Continue with GitHub</button>
        </form>
        <p className="item-meta">New to Refline? Your account is created automatically on first sign-in.</p>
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
