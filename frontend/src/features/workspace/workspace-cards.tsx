import Link from 'next/link';
import { AvatarGroup,tone } from '@/components/avatar';
import { Icon } from '@/components/icon';
import { usePages } from '@/lib/use-pages';
import type { Member,Repository,Workspace } from '../auth/api';
import { roleLabels } from '../members/labels';
import { timeAgo } from './last-opened';

const useMembers=(userId:string,id:string)=>usePages<Member>(['members',userId,id],`workspaces/${id}/members`);

// Only loaded pages can be counted, so a count that may be higher carries a plus sign.
function counted(query:{isSuccess:boolean;hasNextPage:boolean},value:number,one:string,many:string) {
  return query.isSuccess?`${value}${query.hasNextPage?'+':''} ${value===1&&!query.hasNextPage?one:many}`:null;
}

export function FeaturedWorkspace({workspace,userId,openedAt}:{workspace:Workspace;userId:string;openedAt?:number}) {
  const members=useMembers(userId,workspace.id);
  const repositories=usePages<Repository>(['repositories',userId,workspace.id],`workspaces/${workspace.id}/repositories`);
  const facts=[workspace.task_prefix,counted(members,members.items.length,'member','members'),counted(repositories,repositories.items.filter(item=>item.state==='active').length,'repository','repositories')].filter(Boolean);
  return <section className="workspace-feature" aria-label={openedAt?'Last opened workspace':'Featured workspace'}>
    <div className="feature-body">
      {openedAt&&<p><Icon name="clock"/>Last opened {timeAgo(openedAt)}</p>}
      <div className="feature-title"><h2>{workspace.name}</h2><span className="chip" data-tone="accent">{roleLabels[workspace.role]}</span></div>
      <p>{facts.join(' · ')}</p>
      <Link className="primary-button" href={`/workspaces/${workspace.id}/overview`}>Open workspace<Icon name="arrowRight"/></Link>
    </div>
    <svg className="feature-art" viewBox="0 0 460 110" aria-hidden="true">
      <path d="M8 78H452"/><path className="feature-branch" d="M130 78C175 78 165 30 210 30H290C335 30 325 78 370 78"/>
      {[[30,78],[130,78],[210,30],[290,30],[370,78],[430,78]].map(([x,y])=><circle key={x} cx={x} cy={y} r="4.5"/>)}
    </svg>
  </section>;
}

export function WorkspaceCard({workspace,userId,onDetails}:{workspace:Workspace;userId:string;onDetails:(opener:HTMLButtonElement)=>void}) {
  const members=useMembers(userId,workspace.id);
  return <article className="workspace-card">
    <span className="workspace-tile" data-tone={tone(workspace.id)} aria-hidden="true"><Icon name="box"/></span>
    <div><h3><Link aria-label={`Open ${workspace.name}`} href={`/workspaces/${workspace.id}/overview`}>{workspace.name}</Link></h3><p>{roleLabels[workspace.role]} · {workspace.task_prefix}</p></div>
    <button type="button" className="icon-button" title="View workspace details" aria-label={`View details of ${workspace.name}`} onClick={event=>onDetails(event.currentTarget)}><Icon name="more"/></button>
    <div className="workspace-card-footer">{members.items.length>0&&<AvatarGroup people={members.items.map(item=>({id:item.user.id,name:item.user.username,imageUrl:item.user.avatar_url}))} max={3} label={`Members of ${workspace.name}`}/>}<Icon name="arrowRight"/></div>
  </article>;
}
