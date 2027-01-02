// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { act,cleanup,renderHook,waitFor } from '@testing-library/react';
import { createElement,type ReactNode } from 'react';
import { afterEach,describe,expect,it,vi } from 'vitest';
import { translator } from '@/lib/i18n/locale';
import { denial,ruleFor,useBranchRules,type BranchRules } from './branch-rules';

type Right=BranchRules['default']['base'];
const right=(role:Right['role'],allowed:boolean,...names:string[]):Right=>({role,allowed,people:names.map(username=>({id:username,username,avatar_url:null,role:username==='vera'?'viewer':'member'}))});
const rights=(value:Right)=>({base:value,merge:value,delete:value});
const rules:BranchRules={version:1,editable:false,default:rights(right('member',true)),branches:[{name:'main',github:null,base:right('admin',false),merge:right('owner',false,'alice','bob'),delete:right('none',false)}]};

it('uses the rule with the exact name, and else the one for other branches',()=>{
  expect(ruleFor(rules,'main').merge.role).toBe('owner');
  for(const name of ['Main','main/next','develop'])expect(ruleFor(rules,name)).toBe(rules.default);
});

describe('denial',()=>{
  const en=translator('en'),th=translator('th');
  it('gives no reason without rules or with the right',()=>{
    expect(denial(en,undefined,'main','merge')).toBeUndefined();
    expect(denial(en,rules,'develop','merge')).toBeUndefined();
  });
  it('names the roles and people that have the right',()=>{
    expect(denial(en,rules,'main','base')).toBe('You cannot create a branch from main. Allowed: Owner and Admin.');
    expect(denial(en,rules,'main','merge')).toBe('You cannot merge into main. Allowed: Owner, alice, bob.');
    expect(denial(en,rules,'main','delete')).toBe('You cannot delete main. Allowed: no one.');
    expect(denial(th,rules,'main','merge')).toBe('คุณ merge เข้า main ไม่ได้ ผู้ที่ทำได้: เจ้าของ, alice, bob');
  });
  it('leaves out a named Viewer, whose right has no effect',()=>{
    const only=(...names:string[])=>({...rules,default:rights(right('none',false,...names))});
    expect(denial(en,only('vera','alice'),'develop','delete')).toBe('You cannot delete develop. Allowed: alice.');
    expect(denial(en,only('vera'),'develop','delete')).toBe('You cannot delete develop. Allowed: no one.');
  });
});

describe('useBranchRules',()=>{
  afterEach(()=>{cleanup();vi.unstubAllGlobals();});
  const setup=()=>{
    const client=new QueryClient({defaultOptions:{queries:{retry:false,staleTime:10_000}}});
    return renderHook(({open}:{open:boolean})=>useBranchRules('user',open?'repo':undefined),{initialProps:{open:true},wrapper:({children}:{children:ReactNode})=>createElement(QueryClientProvider,{client},children)});
  };
  it('forgets a refusal when the next reading fails, because only the API decides',async()=>{
    const fetcher=vi.fn<typeof fetch>(async()=>Response.json(rules));
    vi.stubGlobal('fetch',fetcher);
    const {result}=setup();
    await waitFor(()=>expect(result.current.data).toEqual(rules));
    fetcher.mockImplementation(async()=>Response.json({code:'service_unavailable',message:'Service unavailable'},{status:503}));
    await act(async()=>{await result.current.refetch();});
    await waitFor(()=>expect(result.current.data).toBeUndefined());
  });
  it('reads the rules again each time a dialog opens',async()=>{
    const fetcher=vi.fn<typeof fetch>(async()=>Response.json(rules));
    vi.stubGlobal('fetch',fetcher);
    const {result,rerender}=setup();
    await waitFor(()=>expect(result.current.data).toEqual(rules));
    rerender({open:false});rerender({open:true});
    await waitFor(()=>expect(fetcher).toHaveBeenCalledTimes(2));
  });
});
