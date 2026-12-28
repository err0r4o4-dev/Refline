import { expect,it } from 'vitest';
import type { Task } from '../tasks/task-model';
import { attention } from './attention';

const task=(id:string,status:Task['status'],due_date:string|null,merge_checks:Task['merge_checks']='none')=>
  ({id,status,due_date,merge_checks} as Task);

it('prioritizes failed CI in Merged, then due tasks oldest first, with each task once',()=>{
  const tasks=[
    task('today','in_progress','2026-12-28'),task('future','todo','2026-12-29'),
    task('done','done','2026-12-25','failed'),task('ci','merged','2026-12-25','failed'),
    task('late','todo','2026-12-26'),task('unscheduled','todo',null),
    task('older','in_progress','2026-12-20'),task('merged','merged','2026-12-26','passed'),
  ];
  expect(attention(tasks,'2026-12-28').map(({task:{id},reason,days})=>[id,reason,days])).toEqual([
    ['ci','ci',0],['older','overdue',8],['late','overdue',2],['today','today',0],
  ]);
});
