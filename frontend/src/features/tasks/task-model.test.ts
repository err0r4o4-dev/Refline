import { describe,expect,it } from 'vitest';
import { groupTasks,compareTaskPosition,formatCardDate,sortTasks,type Task } from './task-model';

describe('board ordering',()=>{
  it('compares bigint positions without losing precision',()=>{
    expect(compareTaskPosition({position:'9007199254740993',id:'a'},{position:'9007199254740992',id:'b'})).toBeGreaterThan(0);
    expect(compareTaskPosition({position:'8',id:'a'},{position:'8',id:'b'})).toBeLessThan(0);
  });

  const task=(id:string,position:string,priority:Task['priority'],due_date:string|null,title:string)=>({id,position,priority,due_date,title}) as Task;
  const items=[task('a','3','low',null,'Beta'),task('b','2','urgent','2026-12-24','alpha'),task('c','1','low','2026-12-21','Gamma')];
  const order=(sort:Parameters<typeof sortTasks>[1])=>sortTasks(items,sort).map(item=>item.id).join('');
  it('sorts by board position, priority, due date and title without changing the input',()=>{
    expect(order('position')).toBe('cba');
    expect(order('priority')).toBe('bca');
    expect(order('due_date')).toBe('cba');
    expect(order('title')).toBe('bac');
    expect(items.map(item=>item.id).join('')).toBe('abc');
  });
  it('puts the newest task first, whatever its board position',()=>{
    const first='019b0000-0000-7000-8000-000000000000',second='019b0000-0001-7000-8000-000000000000',third='019c0000-0000-7000-8000-000000000000';
    const stored=[task(second,'1','low',null,'B'),task(third,'3','low',null,'C'),task(first,'2','low',null,'A')];
    expect(sortTasks(stored,'newest').map(item=>item.id)).toEqual([third,second,first]);
  });
});

it('shows the year of a due date on a card only when it differs',()=>{
  const now=new Date('2026-12-20T12:00:00Z');
  expect(formatCardDate('2026-12-24',now)).toBe('Dec 24');
  expect(formatCardDate('2027-01-05',now)).toBe('Jan 5, 2027');
});

it('groups tasks by due date and keeps completed tasks last',()=>{
  const task=(id:string,due_date:string|null,status='todo')=>({id,due_date,status}) as Task;
  const groups=groupTasks([task('a','2026-12-19'),task('b','2026-12-20'),task('c','2026-12-21'),task('d',null),task('e','2026-12-01','done')],'2026-12-20');
  expect(groups.map(group=>[group.id,group.tasks.map(item=>item.id)])).toEqual([['overdue',['a']],['today',['b']],['upcoming',['c']],['unscheduled',['d']],['completed',['e']]]);
  expect(groupTasks([],'2026-12-20')).toEqual([]);
});
