import { Avatar } from '@/components/avatar';
import { Icon,type IconName } from '@/components/icon';
import type { Activity,Member } from '../auth/api';

const actions:Record<string,string>={
  'task.created':'created a task','task.updated':'updated a task','task.archived':'archived a task',
  'label.created':'created a label','label.updated':'updated a label','label.deleted':'removed a label',
  'repository.connected':'connected a repository','repository.disconnected':'disconnected a repository','repository.unavailable':'reported a repository as unavailable','repository.available':'made a repository available again',
  'member.role_changed':'changed a member role','member.removed':'removed a member','member.joined':'joined the workspace',
  'invitation.created':'created an invitation','invitation.revoked':'revoked an invitation','invitation.repository_access':'updated repository access',
  'branch.pending':'requested branch creation','branch.created':'created a branch','branch.failed':'could not create a branch','branch.conflict':'encountered a branch conflict','branch.unknown':'has an unconfirmed branch creation',
};
const icons:Record<string,IconName>={task:'checkSquare',label:'tag',repository:'database',member:'users',invitation:'mail',branch:'branch'};
const outcomes={success:'Succeeded',failure:'Failed',pending:'Pending'} as const;
const timeFormat=new Intl.DateTimeFormat('en',{timeStyle:'short'});
const dayFormat=new Intl.DateTimeFormat('en',{dateStyle:'medium'});

function details({metadata}:Activity):string[] {
  const text=(key:string)=>{const value=metadata[key];return typeof value==='string'?value:'';};
  return [text('username'),text('repository'),text('branch_name'),text('from')&&text('to')?`${text('from')} to ${text('to')}`:text('role')].filter(Boolean);
}

export function groupByDay(items:Activity[],now=new Date()):{day:string;label:string;items:Activity[]}[] {
  const yesterday=new Date(now);yesterday.setDate(now.getDate()-1);
  const groups:{day:string;label:string;items:Activity[]}[]=[];
  for(const item of items){
    const day=dayFormat.format(new Date(item.created_at));
    const last=groups.at(-1);
    if(last?.day===day)last.items.push(item);
    else groups.push({day,label:day===dayFormat.format(now)?'Today':day===dayFormat.format(yesterday)?'Yesterday':'',items:[item]});
  }
  return groups;
}

export function ActivityItem({item,members,showDate=false}:{item:Activity;members:Member[];showDate?:boolean}) {
  const user=members.find(member=>member.user.id===item.actor_id)?.user;
  const actor=user?.username??(item.actor_id?'A workspace member':'GitHub');
  const created=new Date(item.created_at);
  return <li className="activity-item">
    {item.actor_id?<Avatar id={item.actor_id} name={actor} imageUrl={user?.avatar_url}/>:<span className="avatar" aria-hidden="true"><Icon name={icons[item.resource_type]??'activity'}/></span>}
    <div><p><strong>{actor}</strong> <span>{actions[item.action]??item.action}</span></p><p className="activity-details">{details(item).map(value=><span className="chip" key={value}>{value}</span>)}{item.outcome!=='success'&&<span className="chip" data-outcome={item.outcome}>{outcomes[item.outcome]}</span>}</p></div>
    <time dateTime={item.created_at}>{showDate&&`${dayFormat.format(created)}, `}{timeFormat.format(created)}</time>
  </li>;
}
