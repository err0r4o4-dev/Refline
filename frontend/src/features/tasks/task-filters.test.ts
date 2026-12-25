import { describe,expect,it } from 'vitest';
import { changeTaskFilters,noFilters,parseTaskFilters } from './task-filters';

const member='019abc00-0000-7000-8000-000000000001';
const parse=(query:string,mine=false)=>parseTaskFilters(new URLSearchParams(query),mine);
const change=(...input:Parameters<typeof changeTaskFilters>)=>Object.fromEntries(new URLSearchParams(changeTaskFilters(...input)));

describe('parseTaskFilters',()=>{
  const query=`q=%20login%20&status=todo&priority=high&assignee=${member}`;
  it('reads every filter',()=>expect(parse(query)).toEqual({q:'login',status:'todo',priority:'high',assignee:member}));
  it('ignores the assignee on My Tasks',()=>expect(parse(query,true)).toEqual({q:'login',status:'todo',priority:'high',assignee:''}));
  it.each(['status=closed','status=todo&status=done','q=%20','q=a%00','q=a&q=b',`q=${'a'.repeat(161)}`,'assignee=1',`assignee=${member.toUpperCase()}`])('ignores %s and keeps the other filters',invalid=>{
    expect(parse(`${invalid}&priority=high`)).toEqual({...noFilters,priority:'high'});
  });
  it.each(['ง','😀'])('counts 160 characters of %s',character=>{
    const q=character.repeat(160);
    expect(parse(new URLSearchParams({q}).toString()).q).toBe(q);
  });
});

describe('changeTaskFilters',()=>{
  it('keeps other parameters and drops an invalid filter',()=>{
    expect(change('?task=t&utm=x&status=closed',{q:'งาน'},'r',false)).toEqual({task:'t',utm:'x',q:'งาน',repository:'r'});
  });
  it('clears only the filters',()=>expect(change('?repository=r&task=t&q=a&status=todo',noFilters,'r',false)).toEqual({repository:'r',task:'t'}));
  it('keeps the current repository while none is selected',()=>expect(change('?repository=r',{priority:'low'},'',false)).toEqual({repository:'r',priority:'low'}));
});
