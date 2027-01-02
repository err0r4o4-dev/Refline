import { describe, expect, it, vi } from 'vitest';
import { forwardBrowserAPI } from './auth-proxy';
import { pageDestination } from './return-path';

const origin = 'http://api:8080';
describe('browser API forwarding', () => {
  it('forwards only approved cookies and mutation headers', async () => {
    const fetcher = vi.fn<typeof fetch>().mockResolvedValue(Response.json({ theme: 'dark' }));
    const request = new Request('http://localhost:3100/api/v1/me', {method:'PATCH',headers:{cookie:'refline_session=fixture; unrelated=private',origin:'http://localhost:3100','x-csrf-token':'fixture-csrf','content-type':'application/json',authorization:'unapproved'},body:'{"theme":"dark"}'});
    const response=await forwardBrowserAPI(request,['me'],origin,fetcher);
    expect(response.status).toBe(200);
    const [url,options]=fetcher.mock.calls[0];
    expect(String(url)).toBe(`${origin}/api/v1/me`);
    const headers=new Headers(options?.headers);
    expect(headers.get('cookie')).toBe('refline_session=fixture');
    expect(headers.get('origin')).toBe('http://localhost:3100');
    expect(headers.get('x-csrf-token')).toBe('fixture-csrf');
    expect(headers.has('authorization')).toBe(false);
    expect(options?.redirect).toBe('manual');
    expect(response.headers.get('cache-control')).toContain('no-store');
  });
  it('rejects non-allowlisted routes and methods without fetching',async()=>{
    const fetcher=vi.fn<typeof fetch>();
    expect((await forwardBrowserAPI(new Request('http://localhost:3100/api/v1/private'),['private'],origin,fetcher)).status).toBe(404);
    expect((await forwardBrowserAPI(new Request('http://localhost:3100/api/v1/me',{method:'DELETE'}),['me'],origin,fetcher)).status).toBe(405);
    expect(fetcher).not.toHaveBeenCalled();
  });
  it('forwards workspace deletion with CSRF and the exact workspace ID',async()=>{
    const id='019abc00-0000-7000-8000-000000000002';
    const fetcher=vi.fn<typeof fetch>().mockResolvedValue(new Response(null,{status:204}));
    const response=await forwardBrowserAPI(new Request(`http://localhost:3100/api/v1/workspaces/${id}`,{method:'DELETE',headers:{'x-csrf-token':'fixture-csrf',origin:'http://localhost:3100'}}),['workspaces',id],origin,fetcher);
    expect(response.status).toBe(204);
    expect(String(fetcher.mock.calls[0][0])).toBe(`${origin}/api/v1/workspaces/${id}`);
    expect(fetcher.mock.calls[0][1]?.method).toBe('DELETE');
    expect(new Headers(fetcher.mock.calls[0][1]?.headers).get('x-csrf-token')).toBe('fixture-csrf');
  });
  it('preserves approved OAuth redirect and cookies without following it',async()=>{
    const headers=new Headers({location:'https://github.com/login/oauth/authorize?state=fixture'});
    headers.append('set-cookie','refline_oauth=fixture; HttpOnly; Path=/');
    headers.append('set-cookie','unrelated=fixture; Path=/');
    const fetcher=vi.fn<typeof fetch>().mockResolvedValue(new Response(null,{status:302,headers}));
    const response=await forwardBrowserAPI(new Request('http://localhost:3100/api/v1/auth/github'),['auth','github'],origin,fetcher);
    expect(response.status).toBe(302);
    expect(response.headers.get('location')).toBe('https://github.com/login/oauth/authorize?state=fixture');
    expect(response.headers.getSetCookie()).toEqual(['refline_oauth=fixture; HttpOnly; Path=/']);
  });
  it('signs the Vercel client identity and ignores forged browser proxy headers',async()=>{
    vi.useFakeTimers();
    vi.setSystemTime(1797840000000);
    try {
      const fetcher=vi.fn<typeof fetch>().mockResolvedValue(new Response(null,{status:302,headers:{location:'https://github.com/login/oauth/authorize?state=fixture'}}));
      const request=new Request('https://refline.example.com/api/v1/auth/github',{headers:{'x-vercel-forwarded-for':'203.0.113.10','x-forwarded-for':'203.0.113.99','x-refline-login-client':'forged'}});
      await forwardBrowserAPI(request,['auth','github'],origin,fetcher,'01'.repeat(32));
      const headers=new Headers(fetcher.mock.calls[0][1]?.headers);
      expect(headers.get('x-refline-login-client')).toBe('3f4e796f4145e36ba7ad442e0384dcc3');
      expect(headers.get('x-refline-login-time')).toBe('1797840000');
      expect(headers.get('x-refline-login-signature')).toBe('ec7caea761ab8f20b45923689f47d79155caaed5916c9fab422b2f7fcb6e2a0e');
      expect(headers.has('x-forwarded-for')).toBe(false);
      expect(headers.has('x-vercel-forwarded-for')).toBe(false);
      const invalid=await forwardBrowserAPI(new Request(request.url,{headers:{'x-vercel-forwarded-for':'203.0.113.10, 203.0.113.11'}}),['auth','github'],origin,fetcher,'01'.repeat(32));
      expect(invalid.headers.get('location')).toBe('/login?error=oauth_failed');
      expect(fetcher).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });
  it('uses only the address header of the deployment mode',async()=>{
    vi.useFakeTimers();
    vi.setSystemTime(1797840000000);
    try {
      const fetcher=vi.fn<typeof fetch>().mockResolvedValue(new Response(null,{status:302,headers:{location:'https://github.com/login/oauth/authorize?state=fixture'}}));
      const start=(headers:Record<string,string>,...mode:['cf-connecting-ip']|[])=>forwardBrowserAPI(new Request('https://refline.example.com/api/v1/auth/github',{headers}),['auth','github'],origin,fetcher,'01'.repeat(32),...mode);
      await start({'cf-connecting-ip':'203.0.113.10','x-vercel-forwarded-for':'203.0.113.99'},'cf-connecting-ip');
      const headers=new Headers(fetcher.mock.calls[0][1]?.headers);
      expect(headers.get('x-refline-login-client')).toBe('3f4e796f4145e36ba7ad442e0384dcc3');
      expect(headers.has('cf-connecting-ip')).toBe(false);
      expect(headers.has('x-vercel-forwarded-for')).toBe(false);
      const refused=[
        await start({'x-vercel-forwarded-for':'203.0.113.10'},'cf-connecting-ip'),
        await start({'cf-connecting-ip':'203.0.113.10'}),
        await start({'cf-connecting-ip':'203.0.113.10, 203.0.113.11'},'cf-connecting-ip'),
      ];
      for (const response of refused) {
        expect(response.status).toBe(302);
        expect(response.headers.get('location')).toBe('/login?error=oauth_failed');
      }
      expect(fetcher).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });
  it('counts one IPv6 network as one client',async()=>{
    const client=async(ip:string)=>{
      const fetcher=vi.fn<typeof fetch>().mockResolvedValue(new Response(null,{status:302,headers:{location:'https://github.com/login/oauth/authorize?state=fixture'}}));
      await forwardBrowserAPI(new Request('https://refline.example.com/api/v1/auth/github',{headers:{'cf-connecting-ip':ip}}),['auth','github'],origin,fetcher,'01'.repeat(32),'cf-connecting-ip');
      return new Headers(fetcher.mock.calls[0][1]?.headers).get('x-refline-login-client');
    };
    const first=await client('2001:db8:1:2::1');
    expect(await client('2001:0DB8:1:2:ffff:ffff:ffff:ffff')).toBe(first);
    expect(await client('2001:db8:1:3::1')).not.toBe(first);
    expect(await client('2001:db8::1')).toBe(await client('2001:db8:0:0:5::'));
    expect(await client('::ffff:203.0.113.10')).not.toBe(await client('::ffff:203.0.113.11'));
  });
  it('rejects unexpected redirect destinations and oversized mutations',async()=>{
    const fetcher=vi.fn<typeof fetch>().mockResolvedValue(new Response(null,{status:302,headers:{location:'https://attacker.invalid'}}));
    expect((await forwardBrowserAPI(new Request('http://localhost:3100/api/v1/auth/github'),['auth','github'],origin,fetcher)).headers.get('location')).toBe('/login?error=oauth_failed');
    const before=fetcher.mock.calls.length;
    expect((await forwardBrowserAPI(new Request('http://localhost:3100/api/v1/me',{method:'PATCH',body:'x'.repeat(17000)}),['me'],origin,fetcher)).status).toBe(400);
    expect(fetcher.mock.calls.length).toBe(before);
  });
  it.each(['oauth_denied','oauth_expired','oauth_failed'])('preserves the callback login error %s',async code=>{
    const fetcher=vi.fn<typeof fetch>().mockResolvedValue(new Response(null,{status:302,headers:{location:`/login?error=${code}`}}));
    const response=await forwardBrowserAPI(new Request('http://localhost:3100/api/v1/auth/github/callback'),['auth','github','callback'],origin,fetcher);
    expect(response.status).toBe(302);
    expect(response.headers.get('location')).toBe(`/login?error=${code}`);
  });
  it.each(['oauth_expired','oauth_failed'])('preserves the login start error %s',async code=>{
    const fetcher=vi.fn<typeof fetch>().mockResolvedValue(new Response(null,{status:302,headers:{location:`/login?error=${code}`}}));
    const response=await forwardBrowserAPI(new Request('http://localhost:3100/api/v1/auth/github'),['auth','github'],origin,fetcher);
    expect(response.headers.get('location')).toBe(`/login?error=${code}`);
  });
  it('never treats a login start as a completed sign-in',async()=>{
    const fetcher=vi.fn<typeof fetch>().mockResolvedValue(new Response(null,{status:302,headers:{location:'/workspaces'}}));
    const response=await forwardBrowserAPI(new Request('http://localhost:3100/api/v1/auth/github'),['auth','github'],origin,fetcher);
    expect(response.headers.get('location')).toBe('/login?error=oauth_failed');
  });
  it.each([['auth','github'],['auth','github','callback']].map(path=>[path.join('/'),path] as const))('redirects %s to login when the API is unavailable or unexpected',async(_name,path)=>{
    const callback=(fetcher:typeof fetch,query='')=>forwardBrowserAPI(new Request(`http://localhost:3100/api/v1/${path.join('/')}${query}`),[...path],origin,fetcher);
    const responses=[
      await callback(vi.fn<typeof fetch>().mockRejectedValue(new Error('private detail'))),
      await callback(vi.fn<typeof fetch>().mockResolvedValue(Response.json({code:'failure'},{status:500}))),
      await callback(vi.fn<typeof fetch>().mockResolvedValue(new Response(null,{status:302,headers:{location:'https://attacker.invalid'}}))),
      await callback(vi.fn<typeof fetch>(),`?code=${'x'.repeat(5000)}`),
    ];
    for(const response of responses){
      expect(response.status).toBe(302);
      expect(response.headers.get('location')).toBe('/login?error=oauth_failed');
      expect(response.headers.get('cache-control')).toContain('no-store');
    }
  });

  const workspace='/workspaces/019abc00-0000-7000-8000-000000000002';
  const redirected=async(path:string[],location:string)=>{
    const fetcher=vi.fn<typeof fetch>().mockResolvedValue(new Response(null,{status:302,headers:{location}}));
    return (await forwardBrowserAPI(new Request(`http://localhost:3100/api/v1/${path.join('/')}`),path,origin,fetcher)).headers.get('location');
  };
  it('completes a sign-in on a board',async()=>{
    expect(await redirected(['auth','github','callback'],`${workspace}/board?q=login`)).toBe(`${workspace}/board?q=login`);
  });
  it.each([`${workspace}/settings`,`${workspace}/board?next=x`,'//attacker.invalid'])('refuses the sign-in destination %s',async location=>{
    expect(await redirected(['auth','github','callback'],location)).toBe('/login?error=oauth_failed');
  });
  it('never treats a board as a login start',async()=>{
    expect(await redirected(['auth','github'],`${workspace}/board`)).toBe('/login?error=oauth_failed');
  });
  it('forwards the longest Thai search in a destination',async()=>{
    const id='019abc00-0000-7000-8000-000000000003';
    const destination=pageDestination(`${workspace}/my-tasks`,new URLSearchParams({q:'ง'.repeat(160),repository:id,task:id,status:'in_progress',priority:'medium'}))!;
    const fetcher=vi.fn<typeof fetch>().mockResolvedValue(new Response(null,{status:302,headers:{location:'https://github.com/login/oauth/authorize?state=x'}}));
    const response=await forwardBrowserAPI(new Request(`http://localhost:3100/api/v1/auth/github?${new URLSearchParams({return_to:destination})}`),['auth','github'],origin,fetcher);
    expect(response.headers.get('location')).toContain('https://github.com/');
    expect(new URL(String(fetcher.mock.calls[0][0])).searchParams.get('return_to')).toBe(destination);
  });

  it('passes only the prefixed cookies used over HTTPS',async()=>{
    const session='__Host-refline_session=fixture; Path=/; HttpOnly; Secure; SameSite=Lax';
    const headers=new Headers({location:'/workspaces'});headers.append('set-cookie',session);
    const fetcher=vi.fn<typeof fetch>().mockResolvedValue(new Response(null,{status:302,headers}));
    const response=await forwardBrowserAPI(new Request('https://refline.example/api/v1/auth/github/callback',{headers:{cookie:'__Host-refline_oauth=fixture; __Host-other=private'}}),['auth','github','callback'],origin,fetcher);
    expect(new Headers(fetcher.mock.calls[0][1]?.headers).get('cookie')).toBe('__Host-refline_oauth=fixture');
    expect(response.headers.getSetCookie()).toEqual([session]);
  });
});

it('forwards a task description at the contract Unicode limit and blocks oversized task bodies',async()=>{
  const id='019abc00-0000-7000-8000-000000000001';
  const route=['workspaces',id,'tasks'];
  const url=`http://localhost:3100/api/v1/${route.join('/')}`;
  const fetcher=vi.fn<typeof fetch>().mockImplementation(async()=>Response.json({id},{status:201}));
  const body=JSON.stringify({repository_id:id,title:'Task',description:'🚀'.repeat(6000)});
  expect((await forwardBrowserAPI(new Request(url,{method:'POST',body}),route,origin,fetcher)).status).toBe(201);
  expect((await forwardBrowserAPI(new Request(url,{method:'POST',body:'x'.repeat(100000)}),route,origin,fetcher)).status).toBe(400);
  expect(fetcher).toHaveBeenCalledTimes(1);
});

it.each(['branch-suggestions','restore','delete'])('forwards task %s POST only',async action=>{
  const id='019abc00-0000-7000-8000-000000000002';
  const segments=['tasks',id,action];
  const fetcher=vi.fn<typeof fetch>().mockResolvedValue(new Response('{}',{status:201,headers:{'content-type':'application/json'}}));
  expect((await forwardBrowserAPI(new Request('http://localhost:3100/api/v1/'+segments.join('/'),{method:'POST',body:'{}'}),segments,origin,fetcher)).status).toBe(201);
  expect((await forwardBrowserAPI(new Request('http://localhost:3100/api/v1/'+segments.join('/')),segments,origin,fetcher)).status).toBe(405);
  expect(fetcher).toHaveBeenCalledTimes(1);
});

it('forwards branch creation and status reads with a stable idempotency key and CSRF header',async()=>{
  const id='019abc00-0000-7000-8000-000000000002';
  const route=['tasks',id,'branches'];
  const url='http://localhost:3100/api/v1/'+route.join('/');
  const fetcher=vi.fn<typeof fetch>().mockImplementation(async()=>Response.json({status:'unknown'},{status:202}));
  const key='019abc00-0000-4000-8000-000000000003';
  const response=await forwardBrowserAPI(new Request(url,{method:'POST',headers:{'Idempotency-Key':key,'X-CSRF-Token':'fixture-csrf'},body:'{}'}),route,origin,fetcher);
  expect(response.status).toBe(202);
  const headers=new Headers(fetcher.mock.calls[0][1]?.headers);
  expect(headers.get('idempotency-key')).toBe(key);
  expect(headers.get('x-csrf-token')).toBe('fixture-csrf');
  expect((await forwardBrowserAPI(new Request(url,{method:'DELETE'}),route,origin,fetcher)).status).toBe(405);
  for(const segments of [route,['tasks',id,'branch-name'],['branches',id],['workspaces',id,'branches']]){
    expect((await forwardBrowserAPI(new Request('http://localhost:3100/api/v1/'+segments.join('/')),segments,origin,fetcher)).status).toBe(202);
  }
  expect(fetcher).toHaveBeenCalledTimes(5);
});

it('forwards GitHub management POST only',async()=>{
  const id='019abc00-0000-7000-8000-000000000002';
  const segments=['workspaces',id,'github-management'];
  const url='http://localhost:3100/api/v1/'+segments.join('/');
  const fetcher=vi.fn<typeof fetch>().mockResolvedValue(new Response('{}',{status:200,headers:{'content-type':'application/json'}}));
  expect((await forwardBrowserAPI(new Request(url,{method:'POST',body:'{"apply":false}'}),segments,origin,fetcher)).status).toBe(200);
  expect((await forwardBrowserAPI(new Request(url,{method:'GET'}),segments,origin,fetcher)).status).toBeGreaterThanOrEqual(400);
  expect(fetcher).toHaveBeenCalledTimes(1);
});

it('forwards the merge view and both pull request changes',async()=>{
  const id='019abc00-0000-7000-8000-000000000002';
  const fetcher=vi.fn<typeof fetch>().mockResolvedValue(new Response('{}',{status:200,headers:{'content-type':'application/json'}}));
  const send=async(method:string,action:string)=>(await forwardBrowserAPI(new Request(`http://localhost:3100/api/v1/branches/${id}/${action}`,{method,headers:{'idempotency-key':id},...(method==='GET'?{}:{body:'{}'})}),['branches',id,action.split('?')[0]],origin,fetcher)).status;
  expect(await send('GET','merge?changes=false')).toBe(200);
  expect(String(fetcher.mock.calls[0][0])).toBe(`${origin}/api/v1/branches/${id}/merge?changes=false`);
  expect(await send('POST','merge')).toBe(200);
  expect(new Headers(fetcher.mock.calls[1][1]?.headers).get('idempotency-key')).toBe(id);
  expect(await send('POST','pull-request')).toBe(200);
  expect(await send('GET','pull-request')).toBe(405);
  expect(await send('DELETE','merge')).toBe(405);
  expect(fetcher).toHaveBeenCalledTimes(3);
});

it('forwards the CI check of merged tasks as POST only',async()=>{
  const path='workspaces/019abc00-0000-7000-8000-000000000002/merge-checks';
  const fetcher=vi.fn<typeof fetch>().mockImplementation(async()=>new Response('{"changed":false}',{status:200,headers:{'content-type':'application/json'}}));
  const send=async(method:string)=>(await forwardBrowserAPI(new Request(`http://localhost:3100/api/v1/${path}`,{method}),path.split('/'),origin,fetcher)).status;
  expect(await send('POST')).toBe(200);
  expect(await send('GET')).toBe(405);
  expect(fetcher).toHaveBeenCalledTimes(1);
});

it('forwards branch deletion, restoring and the notification settings of known providers only',async()=>{
  const id='019abc00-0000-7000-8000-000000000002';
  const fetcher=vi.fn<typeof fetch>().mockImplementation(async()=>new Response('{}',{status:200,headers:{'content-type':'application/json'}}));
  const send=async(method:string,path:string)=>(await forwardBrowserAPI(new Request(`http://localhost:3100/api/v1/${path}`,{method,headers:{'idempotency-key':id},...(method==='PUT'||method==='POST'&&/\/(delete|restore)$/.test(path)?{body:'{}'}:{})}),path.split('/'),origin,fetcher)).status;
  expect(await send('POST',`branches/${id}/delete`)).toBe(200);
  expect(new Headers(fetcher.mock.calls[0][1]?.headers).get('idempotency-key')).toBe(id);
  expect(await send('POST',`branches/${id}/restore`)).toBe(200);
  const base=`workspaces/${id}/notifications`;
  expect(await send('GET',base)).toBe(200);
  for(const provider of ['discord','slack']){
    expect(await send('PUT',`${base}/${provider}`)).toBe(200);
    expect(await send('POST',`${base}/${provider}/test`)).toBe(200);
    expect(await send('DELETE',`${base}/${provider}`)).toBe(200);
  }
  expect(fetcher).toHaveBeenCalledTimes(9);
  for(const [method,path] of [['DELETE',`branches/${id}/delete`],['GET',`branches/${id}/restore`],['POST',base],['GET',`${base}/discord`],['PUT',`${base}/teams`]])expect(await send(method,path)).toBeGreaterThanOrEqual(400);
  expect(fetcher).toHaveBeenCalledTimes(9);
});

it('forwards the branch rules of a repository as GET and PUT only',async()=>{
  const path='repositories/019abc00-0000-7000-8000-000000000002/branch-rules';
  const fetcher=vi.fn<typeof fetch>().mockImplementation(async()=>new Response('{}',{status:200,headers:{'content-type':'application/json'}}));
  const send=async(method:string,query='')=>(await forwardBrowserAPI(new Request(`http://localhost:3100/api/v1/${path}${query}`,{method,...(method==='PUT'?{body:'{}',headers:{'X-CSRF-Token':'fixture-csrf'}}:{})}),path.split('/'),origin,fetcher)).status;
  expect(await send('GET','?github=true')).toBe(200);
  expect(String(fetcher.mock.calls[0][0])).toBe(`${origin}/api/v1/${path}?github=true`);
  expect(await send('PUT')).toBe(200);
  expect(new Headers(fetcher.mock.calls[1][1]?.headers).get('x-csrf-token')).toBe('fixture-csrf');
  expect(await send('DELETE')).toBe(405);
  expect(await send('POST')).toBe(405);
  expect(fetcher).toHaveBeenCalledTimes(2);
});
