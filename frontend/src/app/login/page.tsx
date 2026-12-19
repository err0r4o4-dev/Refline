import Image from 'next/image';
import Link from 'next/link';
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
  return <main className="foundation">
    <section className="foundation-panel" aria-labelledby="login-title">
      <div className="foundation-brand"><Image src="/refline-mark.svg" alt="" width={44} height={44} priority/><h1>Refline</h1></div>
      <h2 id="login-title" className="screen-title">Sign in to Refline</h2>
      <p className="foundation-description">Connect your GitHub account to join your developer workspace.</p>
      {message && <p className="form-error" role="alert">{message}</p>}
      <form action={`${appOrigin}/api/v1/auth/github`} method="get" className="foundation-links">
        <input type="hidden" name="return_to" value="/workspaces"/>
        <button className="primary-button" type="submit">Continue with GitHub</button>
      </form>
      <Link className="secondary-link" href="/">Back to Refline</Link>
    </section>
  </main>;
}
