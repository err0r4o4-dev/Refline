import { expect,it } from 'vitest';
import { parseLastOpened,timeAgo } from './last-opened';

it('reads a stored visit and ignores damaged values',()=>{
  expect(parseLastOpened('{"id":"a","at":5}')).toEqual({id:'a',at:5});
  for(const raw of [null,'','{','null','[]','{"id":1,"at":5}','{"id":"a","at":"5"}'])expect(parseLastOpened(raw)).toBeNull();
});

it('describes how long ago a workspace was opened',()=>{
  const now=1_800_000_000_000,minute=60_000;
  expect([0,-5,5,120,60*24,60*24*3].map(minutes=>timeAgo(now-minutes*minute,now))).toEqual(['just now','just now','5 minutes ago','2 hours ago','yesterday','3 days ago']);
});
