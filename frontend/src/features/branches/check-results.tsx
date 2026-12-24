'use client';

import { Icon,type IconName } from '@/components/icon';
import type { components } from '@/lib/api-types';
import type { MessageKey } from '@/lib/i18n/messages/en';
import { useT } from '@/lib/i18n/provider';
import { CheckLogo } from './check-logo';

export type MergeChecks=components['schemas']['MergeChecks'];

const checkKeys:Record<MergeChecks['state'],MessageKey>={failed:'merge.ci.failed',running:'merge.ci.running',passed:'merge.ci.passed',none:'merge.ci.none',unavailable:'merge.ci.unavailable'};
const checkIcons:Record<MergeChecks['state'],IconName>={failed:'close',running:'clock',passed:'check',none:'info',unavailable:'info'};
const checkItemKeys:Record<MergeChecks['items'][number]['state'],MessageKey>={failed:'merge.ci.item.failed',running:'merge.ci.item.running',passed:'merge.ci.item.passed'};

function secureLink(value:string|null) {
  if(!value)return null;
  try{const url=new URL(value);return url.protocol==='https:'&&!url.username&&!url.password?url.href:null;}
  catch{return null;}
}

// CI informs the decision. Whether it is required is up to the branch protection on GitHub.
export function CheckResults({checks,canMerge=false,merged=false,waiting=false}:{checks:MergeChecks;canMerge?:boolean;merged?:boolean;waiting?:boolean}) {
  const t=useT();
  const {state,total,items}=checks;
  const text=t(waiting?'merge.ci.waiting':merged&&state==='unavailable'?'merge.ci.unavailableMerged':checkKeys[state],{failed:items.filter(item=>item.state==='failed').length,total});
  const hint=canMerge&&(state==='failed'?'merge.ci.failedHint':(waiting||state==='running')&&'merge.ci.runningHint');
  const summary=<span className="merge-checks-summary" data-tone={state==='failed'?'danger':state==='passed'?'success':undefined}>{waiting?<span className="button-spinner" aria-hidden="true"/>:<Icon name={checkIcons[state]}/>}<span>{hint?`${text} ${t(hint)}`:text}</span></span>;
  return <div className="merge-checks" aria-live="polite" key={state}>
    {!items.length?<p>{summary}</p>:<div className="merge-changes"><p>{summary}</p>
      <ul>{items.map((item,index)=>{const href=secureLink(item.url);return <li key={index}><span className="merge-check-name">{item.provider?<CheckLogo provider={item.provider}/>:<Icon name="box"/>}{href?<a href={href} target="_blank" rel="noreferrer">{item.name}</a>:<span>{item.name}</span>}</span><span className="item-meta merge-check-state">{item.state==='running'&&<span className="button-spinner" aria-hidden="true"/>}{t(checkItemKeys[item.state])}</span></li>;})}</ul>
      {total>items.length&&<p className="item-meta">{t('merge.truncated',{shown:items.length})}</p>}
    </div>}
  </div>;
}
