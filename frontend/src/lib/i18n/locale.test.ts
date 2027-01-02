import { readdirSync,readFileSync } from 'node:fs';
import { expect,it } from 'vitest';
import { en } from './messages/en';
import { th } from './messages/th';
import { defaultLocale,msg,parseLocale,translate,translator } from './locale';

it.each([['th','th'],['en','en'],['fr',defaultLocale],[undefined,defaultLocale],['constructor',defaultLocale],['TH',defaultLocale]])('parses %s as %s',(value,expected)=>{
  expect(parseLocale(value)).toBe(expected);
});

it('keeps the Thai dictionary in step with English',()=>{
  expect(Object.keys(th).sort()).toEqual(Object.keys(en).sort());
  for(const key of Object.keys(en) as (keyof typeof en)[]){
    expect(th[key].match(/\{\w+\}/g)?.sort()??[]).toEqual(en[key].match(/\{\w+\}/g)?.sort()??[]);
  }
});

it('translates and fills placeholders',()=>{
  expect(translate('en','nav.overview')).toBe('Overview');
  expect(translate('th','nav.overview')).toBe(th['nav.overview']);
  expect(translate('en','tasks.count',{count:3})).toBe('3 tasks');
});

it('formats dates and relative times in Thai without switching to the Buddhist calendar',async()=>{
  const {formatDate}=await import('@/features/members/labels');
  const {timeAgo}=await import('@/features/workspace/last-opened');
  const {groupByDay}=await import('@/features/activity/activity-feed');
  expect(formatDate('2026-12-21T00:00:00Z','th')).toContain('2026');
  expect(timeAgo(0,10_000,'th')).toBe(th['time.justNow']);
  const now=new Date('2026-12-21T12:00:00Z');
  const item={id:'1',created_at:now.toISOString()} as never;
  expect(groupByDay([item],now,'th')[0].label).toBe(th['activity.today']);
  expect(groupByDay([item],now)[0].label).toBe(en['activity.today']);
});

it('shows AI naming failures from the API in the current language',()=>{
  const source=readFileSync(new URL('../../../../backend/internal/branch/http.go',import.meta.url),'utf8');
  for(const key of ['branchDlg.error.aiLimit','branchDlg.error.aiUnavailable','branchDlg.error.aiInvalid'] as const){
    // The API sends English text with codes it shares with other failures, so the English entry must match it exactly.
    expect(source).toContain(`"${en[key]}"`);
    expect(msg(translator('th'),en[key])).toBe(th[key]);
    expect(msg(translator('en'),en[key])).toBe(en[key]);
  }
  expect(msg(translator('th'),'Unlisted message')).toBe('Unlisted message');
});

// Every message the API can return is shown to people, so each needs an entry whose English text matches it exactly.
// Webhook errors are left out because only GitHub receives them.
function apiMessages() {
  const root=new URL('../../../../backend/internal/',import.meta.url);
  const messages=new Set<string>();
  for(const file of readdirSync(root,{recursive:true,encoding:'utf8'})){
    if(!file.endsWith('.go')||file.endsWith('_test.go'))continue;
    for(const line of readFileSync(new URL(file.replaceAll('\\','/'),root),'utf8').split('\n')){
      const call=/\b(?:Error|writeError)\(w, (?!r \*)/.test(line)&&!/(?:conflict|denied)\.Code, (?:conflict|denied)\.Message/.test(line);
      const text=(call?/"[a-z_]+", "([^"]+)"\)/:/Code: "[a-z_]+", Message: "([^"]+)"/).exec(line)?.[1];
      // A message built at run time cannot be checked here, so it has to be a fixed string.
      if(call&&!text)throw new Error(`No fixed error message in ${file}: ${line.trim()}`);
      if(text&&!/webhook/i.test(text))messages.add(text);
    }
  }
  const proxy=readFileSync(new URL('../auth-proxy.ts',import.meta.url),'utf8')+readFileSync(new URL('../../app/api/v1/[...path]/route.ts',import.meta.url),'utf8');
  for(const [,text] of proxy.matchAll(/'[a-z_]+',(?:message:)?'([A-Z][^']+)'/g))messages.add(text);
  return [...messages];
}

it('translates every message the API can return',()=>{
  const messages=apiMessages();
  expect(messages).toEqual(expect.arrayContaining(['Permission denied','Task changed. Refresh and try again','Method not allowed','API unavailable','Unexpected API response']));
  expect(messages.filter(text=>!/[\u0E00-\u0E7F]/.test(msg(translator('th'),text)))).toEqual([]);
  for(const text of messages)expect(msg(translator('en'),text)).toBe(text);
});

it.each(['Failed to fetch','NetworkError when attempting to fetch resource.','Load failed'])('explains the browser failure "%s"',text=>{
  expect(msg(translator('en'),text)).toBe(en['error.network']);
  expect(msg(translator('th'),text)).toBe(th['error.network']);
});
