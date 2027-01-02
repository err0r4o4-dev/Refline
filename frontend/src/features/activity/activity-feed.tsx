import Link from 'next/link';
import { Avatar } from '@/components/avatar';
import { Icon,type IconName } from '@/components/icon';
import { intlLocale,translate,type Locale,type Translate } from '@/lib/i18n/locale';
import type { MessageKey } from '@/lib/i18n/messages/en';
import { useLocale,useT } from '@/lib/i18n/provider';
import type { Activity,Member } from '../auth/api';
import { timeAgo } from '../workspace/last-opened';

const actions:Record<string,MessageKey>={'workspace.created':'action.workspace.created','workspace.updated':'action.workspace.updated','workspace.archived':'action.workspace.archived','workspace.github_management_enabled':'action.workspace.github_management_enabled','task.created':'action.task.created','task.updated':'action.task.updated','task.archived':'action.task.archived','task.restored':'action.task.restored','task.deleted':'action.task.deleted','task.started':'action.task.started','task.merged':'action.task.merged','task.reopened':'action.task.reopened','task.completed':'action.task.completed','label.created':'action.label.created','label.updated':'action.label.updated','label.deleted':'action.label.deleted','repository.connected':'action.repository.connected','repository.disconnected':'action.repository.disconnected','repository.unavailable':'action.repository.unavailable','repository.available':'action.repository.available','member.role_changed':'action.member.role_changed','member.removed':'action.member.removed','member.joined':'action.member.joined','invitation.created':'action.invitation.created','invitation.revoked':'action.invitation.revoked','invitation.repository_access':'action.invitation.repository_access','branch.pending':'action.branch.pending','branch.created':'action.branch.created','branch.failed':'action.branch.failed','branch.conflict':'action.branch.conflict','branch.unknown':'action.branch.unknown','branch.pr_opened':'action.branch.pr_opened','branch.merged':'action.branch.merged','branch.merge_failed':'action.branch.merge_failed','branch.deleted':'action.branch.deleted','branch.deleted_unmerged':'action.branch.deleted_unmerged','branch.deleted_on_github':'action.branch.deleted_on_github','branch.delete_failed':'action.branch.delete_failed','branch.restored':'action.branch.restored','branch.restore_failed':'action.branch.restore_failed','branch_rules.updated':'action.branch_rules.updated','notification.saved':'action.notification.saved','notification.removed':'action.notification.removed'};
const icons:Record<string,IconName>={workspace:'box',task:'checkSquare',label:'tag',repository:'database',member:'users',invitation:'mail',branch:'branch',notification:'bell'};
const outcomes={success:'outcome.success',failure:'outcome.failure',pending:'outcome.pending'} as const satisfies Record<Activity['outcome'],MessageKey>;
const timeFormat=(locale:Locale)=>new Intl.DateTimeFormat(intlLocale[locale],{timeStyle:'short'});
const dayFormat=(locale:Locale)=>new Intl.DateTimeFormat(intlLocale[locale],{dateStyle:'medium'});
const failedBranchActions=new Set(['branch.failed','branch.conflict','branch.merge_failed','branch.delete_failed','branch.restore_failed']);

export function activityNode({action,outcome}:Activity):'merge'|'branch'|'failed'|null {
  if(!action.startsWith('branch.'))return null;
  if(outcome==='failure'||failedBranchActions.has(action))return 'failed';
  if(outcome!=='success')return null;
  if(action==='branch.merged')return 'merge';
  return action==='branch.created'?'branch':null;
}

// Where an event leads. Without a resource the user cannot read it, and a removed member or a label has no page.
export function activityHref({workspace_id,action,resource_type,resource_id,task_id}:Activity):string|null {
  const base=`/workspaces/${encodeURIComponent(workspace_id)}`;
  if(task_id)return `${base}/board?task=${encodeURIComponent(task_id)}`;
  if(!resource_id||action==='member.removed')return null;
  switch(resource_type){
    case 'repository':return `${base}/settings?tab=${action==='branch_rules.updated'?'rules':'integrations'}`;
    case 'notification':return `${base}/settings?tab=notifications`;
    case 'workspace':return `${base}/settings?tab=general`;
    case 'member':return `${base}/members`;
    case 'invitation':return `${base}/members?tab=invites`;
    default:return null;
  }
}

function details({metadata}:Activity,t:Translate):string[] {
  const text=(key:string)=>{const value=metadata[key];return typeof value==='string'?value:'';};
  const provider={discord:'Discord',slack:'Slack'}[text('provider')]??'';
  return [provider,text('username'),text('repository'),text('branch_name'),text('number')&&`#${text('number')}`,text('from')&&text('to')?t('activity.fromTo',{from:text('from'),to:text('to')}):text('role')].filter(Boolean);
}

export function groupByDay(items:Activity[],now=new Date(),locale:Locale='en'):{day:string;label:string;items:Activity[]}[] {
  const format=dayFormat(locale);
  const yesterday=new Date(now);yesterday.setDate(now.getDate()-1);
  const groups:{day:string;label:string;items:Activity[]}[]=[];
  for(const item of items){
    const day=format.format(new Date(item.created_at));
    const last=groups.at(-1);
    if(last?.day===day)last.items.push(item);
    else groups.push({day,label:day===format.format(now)?translate(locale,'activity.today'):day===format.format(yesterday)?translate(locale,'activity.yesterday'):'',items:[item]});
  }
  return groups;
}

export function ActivityItem({item,members,timeline=false,compactAt}:{item:Activity;members:Member[];timeline?:boolean;compactAt?:number}) {
  const t=useT();
  const {locale}=useLocale();
  const user=members.find(member=>member.user.id===item.actor_id)?.user;
  const actor=user?.username??(item.actor_id?t('activity.someMember'):'GitHub');
  const created=new Date(item.created_at);
  const action=actions[item.action];
  const compact=compactAt!==undefined;
  const context=details(item,t);
  const outcome=item.outcome!=='success'?<span className="chip" data-outcome={item.outcome}>{t(outcomes[item.outcome])}</span>:null;
  const href=activityHref(item);
  const content=<>
    {item.actor_id?<Avatar id={item.actor_id} name={actor} imageUrl={user?.avatar_url}/>:<span className="avatar" aria-hidden="true"><Icon name={icons[item.resource_type]??'activity'}/></span>}
    <div>
      <p title={compact&&context.length?context.join(' · '):undefined}>
        {compact&&outcome}<strong>{actor}</strong> <span>{action?t(action):item.action}</span>
        {compact&&context.length>0&&<span className="sr-only">{` · ${context.join(' · ')}`}</span>}
      </p>
      {!compact&&<p className="activity-details">{context.map(value=><span className="chip" key={value}>{value}</span>)}{outcome}</p>}
    </div>
    <time dateTime={item.created_at} title={compact?`${dayFormat(locale).format(created)}, ${timeFormat(locale).format(created)}`:undefined}>{compact?timeAgo(created.getTime(),compactAt,locale):timeFormat(locale).format(created)}</time>
    {href&&<Icon name="arrowRight"/>}
  </>;
  return <li className="activity-item" data-node={timeline?activityNode(item)??undefined:undefined} data-compact={compact||undefined}>
    {href?<Link className="activity-row" href={href}>{content}</Link>:<div className="activity-row">{content}</div>}
  </li>;
}
