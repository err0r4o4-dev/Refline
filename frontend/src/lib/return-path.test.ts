import { readFileSync } from 'node:fs';
import { describe,expect,it } from 'vitest';
import { pageDestination,returnPath,signInPath } from './return-path';

// The API tests read the same file, so both sides accept the same destinations.
const cases=JSON.parse(readFileSync(new URL('../../../backend/internal/auth/testdata/return_paths.json',import.meta.url),'utf8')) as {valid:{input:string;output:string}[];invalid:string[]};
const workspace='/workspaces/019abc00-0000-7000-8000-000000000002';
const id='019abc00-0000-7000-8000-000000000003';

describe('returnPath',()=>{
  it.each(cases.valid)('accepts $input',({input,output})=>{expect(returnPath(input)).toBe(output);expect(returnPath(output)).toBe(output);});
  it.each(cases.invalid)('rejects %j',input=>expect(returnPath(input)).toBeNull());
  it.each([undefined,'',[`${workspace}/board`]])('has no destination for %j',value=>expect(returnPath(value)).toBeNull());
});

describe('pageDestination',()=>{
  const destination=(path:string,params:string|Record<string,string>='')=>pageDestination(path,new URLSearchParams(params));
  it('drops parameters that do not belong to the page',()=>{
    expect(destination(`${workspace}/board`,'utm_source=x&status=closed&task=1&q=login')).toBe(`${workspace}/board?q=login`);
    expect(destination(`${workspace}/board`,`repository=${id}&repository=${id}`)).toBe(`${workspace}/board`);
    expect(destination(`${workspace}/my-tasks`,`assignee=${id}&task=${id}`)).toBe(`${workspace}/my-tasks?task=${id}`);
  });
  it.each([`${workspace}/settings`,'/workspaces','/workspaces/other/board','/login'])('has none for %s',path=>expect(destination(path)).toBeNull());
  it.each(['ง'.repeat(160),"~*'()! +&=#?/\\%"])('is always a valid destination with the search %s',q=>{
    const result=destination(`${workspace}/board`,{q,repository:id,task:id,assignee:id,status:'in_progress',priority:'medium'});
    expect(result).not.toBeNull();
    expect(returnPath(result)).toBe(result);
    expect(new URL(result!,'http://x').searchParams.get('q')).toBe(q);
  });
});

describe('signInPath',()=>{
  it('carries the destination',()=>{
    const path=`${workspace}/board?q=${encodeURIComponent('งาน & x')}`;
    const result=new URL(signInPath(path,true),'http://x');
    expect(result.pathname).toBe('/login');
    expect(Object.fromEntries(result.searchParams)).toEqual({reauthorize:'1',return_to:path});
  });
  it.each([null,'/workspaces'])('stays short for %s',path=>{expect(signInPath(path)).toBe('/login');expect(signInPath(path,true)).toBe('/login?reauthorize=1');});
});
