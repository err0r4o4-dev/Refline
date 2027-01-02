import { createHmac } from 'node:crypto';
import { isIP } from 'node:net';
import { returnPath } from './return-path';
import type { LoginAddressHeader } from './server-config';
import { uuidV7 } from './uuid';

const cookieNames = new Set(['refline_session','refline_oauth','__Host-refline_session','__Host-refline_oauth']);
const responseHeaders = {'Cache-Control':'private, no-store','Referrer-Policy':'no-referrer','X-Content-Type-Options':'nosniff'};

function error(status: number, code: string, message: string): Response {
  return Response.json({code,message,request_id:crypto.randomUUID()},{status,headers:responseHeaders});
}

const loginPath='auth/github';
const callbackPath='auth/github/callback';
const loginErrors=new Set(['/login?error=oauth_denied','/login?error=oauth_expired','/login?error=oauth_failed']);

function isNavigation(path:string):boolean { return path===loginPath || path===callbackPath; }

// Both OAuth endpoints are browser navigations, so their failures return to the login page.
function failure(path:string,status:number,code:string,message:string):Response {
  if (isNavigation(path)) return new Response(null,{status:302,headers:{...responseHeaders,Location:'/login?error=oauth_failed'}});
  return error(status,code,message);
}

// The webhook is absent on purpose, because GitHub calls the API directly.
const resourceMethods=new Map([
  ['workspaces/:id',['GET','PATCH','DELETE']],
  ['workspaces/:id/github/installation-url',['GET']],
  ['workspaces/:id/repositories',['GET','POST']],
  ['workspaces/:id/repositories/available',['GET']],
  ['workspaces/:id/members',['GET']],
  ['workspaces/:id/members/sync',['POST']],
  ['workspaces/:id/github-management',['POST']],
  ['workspaces/github/repositories',['GET']],
  ['workspaces/github/installation-url',['GET']],
  ['workspaces/:id/members/:id',['PATCH','DELETE']],
  ['workspaces/:id/invitations',['GET','POST']],
  ['workspaces/:id/invitations/:id',['DELETE']],
  ['workspaces/:id/activity',['GET']],
  ['workspaces/:id/tasks',['GET','POST']],
  ['workspaces/:id/merge-checks',['POST']],
  ['tasks/:id',['GET','PATCH','DELETE']],
  ['tasks/:id/restore',['POST']],
  ['tasks/:id/delete',['POST']],
  ['tasks/:id/branch-suggestions',['POST']],
  ['tasks/:id/branches',['GET','POST']],
  ['tasks/:id/branch-name',['GET']],
  ['branches/:id',['GET']],
  ['branches/:id/merge',['GET','POST']],
  ['branches/:id/pull-request',['POST']],
  ['branches/:id/delete',['POST']],
  ['branches/:id/restore',['POST']],
  ['workspaces/:id/notifications',['GET']],
  ['workspaces/:id/notifications/discord',['PUT','DELETE']],
  ['workspaces/:id/notifications/slack',['PUT','DELETE']],
  ['workspaces/:id/notifications/discord/test',['POST']],
  ['workspaces/:id/notifications/slack/test',['POST']],
  ['workspaces/:id/branches',['GET']],
  ['invitations/:id/accept',['POST']],
  ['repositories/:id',['GET','DELETE']],
  ['repositories/:id/remote-branches',['GET']],
  ['repositories/:id/branch-rules',['GET','PUT']],
]);

function methods(path: string): string[] | undefined {
  if (isNavigation(path)) return ['GET'];
  if (path === 'auth/logout') return ['POST'];
  if (path === 'me') return ['GET','PATCH'];
  if (path === 'workspaces') return ['GET','POST'];
  if (path === 'invitations') return ['GET'];
  return resourceMethods.get(path.split('/').map(part=>uuidV7.test(part)?':id':part).join('/'));
}

function cookieName(value: string): string { return value.split('=',1)[0].trim(); }

// Returns the location to send, or null when the API must not redirect there.
function approvedRedirect(path:string,location:string): string | null {
  if (!isNavigation(path)) return null;
  if (loginErrors.has(location)) return location;
  if (path === callbackPath) return returnPath(location);
  try {
    const url = new URL(location);
    return url.origin === 'https://github.com' && url.pathname === '/login/oauth/authorize' && !url.username && !url.password && !url.hash ? location : null;
  } catch { return null; }
}

// One visitor usually controls a whole IPv6 /64 network, so the network is the client and not the single address.
function clientAddress(ip:string,version:number):string {
  if (version!==6) return ip;
  const address=new URL(`http://[${ip}]`).hostname.slice(1,-1);
  if (address.startsWith('::ffff:')) return address;
  const [head,tail]=address.split('::');
  const groups=head?head.split(':'):[];
  const rest=tail?tail.split(':'):[];
  while (groups.length+rest.length<8) groups.push('0');
  return `${[...groups,...rest].slice(0,4).join(':')}::/64`;
}

async function boundedBody(request: Request,limit:number): Promise<Uint8Array<ArrayBuffer> | undefined> {
  if (!request.body) return undefined;
  const reader=request.body.getReader();
  const bytes=new Uint8Array(limit);
  let count=0;
  try {
    for (;;) {
      const {done,value}=await reader.read();
      if (done) return bytes.slice(0,count);
      if (count+value.length>bytes.length) { await reader.cancel(); throw new Error('Request body too large'); }
      bytes.set(value,count); count+=value.length;
    }
  } finally { reader.releaseLock(); }
}

export async function forwardBrowserAPI(request: Request,segments:string[],apiOrigin:string,fetcher:typeof fetch=fetch,loginProxyKey?:string,loginAddressHeader:LoginAddressHeader='x-vercel-forwarded-for'):Promise<Response> {
  const path=segments.join('/');
  const allowed=methods(path);
  if (!allowed) return error(404,'not_found','Resource not found');
  if (!allowed.includes(request.method)) return error(405,'method_not_allowed','Method not allowed');
  const query=new URL(request.url).search;
  if (query.length>4096) return failure(path,400,'invalid_input','Request query too large');
  const headers=new Headers();
  if (path===loginPath && loginProxyKey) {
    // Only the header that the edge of this deployment overwrites is used, with no
    // fallback. Browser-supplied identity and signature headers are never forwarded.
    const ip=request.headers.get(loginAddressHeader)??'';
    const version=isIP(ip);
    if (!version || ip.includes('%')) return failure(path,400,'invalid_input','Client address unavailable');
    const address=clientAddress(ip,version);
    const key=Buffer.from(loginProxyKey,'hex');
    const client=createHmac('sha256',key).update(`refline-login-client:v1:${address}`).digest('hex').slice(0,32);
    const timestamp=String(Math.floor(Date.now()/1000));
    const signature=createHmac('sha256',key).update(`refline-login:v1:${timestamp}:${client}`).digest('hex');
    headers.set('x-refline-login-client',client);
    headers.set('x-refline-login-time',timestamp);
    headers.set('x-refline-login-signature',signature);
  }
  for (const key of ['content-type','origin','x-csrf-token','idempotency-key']) {
    const value=request.headers.get(key); if (value) headers.set(key,value);
  }
  const cookies=request.headers.get('cookie')?.split(';').map(cookie=>cookie.trim()).filter(cookie=>cookieNames.has(cookieName(cookie)));
  if (cookies?.length) headers.set('cookie',cookies.join('; '));
  let body:Uint8Array<ArrayBuffer> | undefined;
  try { body=await boundedBody(request, (segments[0]===`tasks` || segments[2]===`tasks`)?96*1024:16*1024); } catch { return error(400,'invalid_input','Invalid request body'); }
  try {
    const upstream=await fetcher(new URL(`/api/v1/${path}${query}`,apiOrigin),{method:request.method,headers,body,redirect:'manual',cache:'no-store',signal:AbortSignal.any([request.signal,AbortSignal.timeout(12000)])});
    const outgoing=new Headers(responseHeaders);
    for (const cookie of upstream.headers.getSetCookie()) {
      if (cookieNames.has(cookieName(cookie))) outgoing.append('set-cookie',cookie);
    }
    const requestId=upstream.headers.get('x-request-id');
    if (requestId) outgoing.set('x-request-id',requestId);
    if (upstream.status===302) {
      const location=upstream.headers.get('location');
      const approved=location&&approvedRedirect(path,location);
      if (!approved) return failure(path,503,'service_unavailable','Unexpected authentication response');
      outgoing.set('location',approved);
      return new Response(null,{status:302,headers:outgoing});
    }
    if (isNavigation(path)) return failure(path,503,'service_unavailable','Unexpected authentication response');
    if (upstream.status===204) return new Response(null,{status:204,headers:outgoing});
    if (!upstream.headers.get('content-type')?.includes('application/json')) return error(503,'service_unavailable','Unexpected API response');
    outgoing.set('content-type','application/json; charset=utf-8');
    return new Response(upstream.body,{status:upstream.status,headers:outgoing});
  } catch { return failure(path,503,'service_unavailable','API unavailable'); }
}
