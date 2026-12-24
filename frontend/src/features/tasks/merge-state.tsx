import { Icon,type IconName } from '@/components/icon';
import { useT } from '@/lib/i18n/provider';
import type { MergeChecks,Task } from './task-model';

const views={waiting:'mergeState.waiting',failed:'mergeState.failed',passed:'mergeState.passed',none:'mergeState.none',unavailable:'mergeState.unavailable'} as const satisfies Record<MergeChecks,string>;
const icons:Record<Exclude<MergeChecks,'waiting'>,IconName>={failed:'close',passed:'check',none:'circle',unavailable:'info'};

// Shows the CI result of the merged code. While CI runs there is no button, because the task moves by itself.
export function MergeState({task,onDone}:{task:Task;onDone?:()=>void}) {
  const t=useT();
  const state=task.merge_checks;
  if(!state)return null;
  return <div className="task-merge">
    <span className="task-merge-state" data-state={state}>{state==='waiting'?<span className="button-spinner" aria-hidden="true"/>:<Icon name={icons[state]}/>}{t(views[state])}</span>
    {onDone&&task.status==='merged'&&state!=='waiting'&&<button type="button" className="secondary-button" onClick={onDone}>{t('mergeState.moveDone')}</button>}
  </div>;
}
