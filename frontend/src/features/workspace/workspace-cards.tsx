import Link from 'next/link';
import { AvatarGroup,tone } from '@/components/avatar';
import { Icon } from '@/components/icon';
import { LinkPending } from '@/components/link-pending';
import { useLocale,useT } from '@/lib/i18n/provider';
import type { Translate } from '@/lib/i18n/locale';
import { usePages } from '@/lib/use-pages';
import type { Member,Repository,Workspace } from '../auth/api';
import { roleKeys } from '../members/labels';
import { timeAgo } from './last-opened';

const useMembers=(userId:string,id:string)=>usePages<Member>(['members',userId,id],`workspaces/${id}/members`);

// Only loaded pages can be counted, so a count that may be higher carries a plus sign.
function counted(t:Translate,query:{isSuccess:boolean;hasNextPage:boolean},value:number,kind:'member'|'repository') {
  return query.isSuccess?t(value===1&&!query.hasNextPage?`count.${kind}.one`:`count.${kind}.many`,{count:`${value}${query.hasNextPage?'+':''}`}):null;
}

export function FeaturedWorkspace({workspace,userId,openedAt}:{workspace:Workspace;userId:string;openedAt?:number}) {
  const t=useT();
  const {locale}=useLocale();
  const members=useMembers(userId,workspace.id);
  const repositories=usePages<Repository>(['repositories',userId,workspace.id],`workspaces/${workspace.id}/repositories`);
  const facts=[workspace.task_prefix,counted(t,members,members.items.length,'member'),counted(t,repositories,repositories.items.filter(item=>item.state==='active').length,'repository')].filter(Boolean);
  return <section className="workspace-feature" aria-label={openedAt?t('workspaces.lastOpenedLabel'):t('workspaces.featuredLabel')}>
    <div className="feature-body">
      {openedAt&&<p><Icon name="clock"/>{t('workspaces.lastOpened',{time:timeAgo(openedAt,undefined,locale)})}</p>}
      <div className="feature-title"><h2>{workspace.name}</h2><span className="chip" data-tone="accent">{t(roleKeys[workspace.role])}</span></div>
      <p>{facts.join(' · ')}</p>
      <Link className="primary-button" href={`/workspaces/${workspace.id}/overview`}>{t('workspaces.open')}<span className="link-arrow"><Icon name="arrowRight"/><LinkPending/></span></Link>
    </div>
    <svg className="feature-art" viewBox="0 0 520 150" aria-hidden="true" focusable="false">
      <path className="main-line" d="M2 28H518"/>
      <g data-tone="merged"><path className="lane" d="M70 28V104Q70 116 82 116H238Q250 116 250 104V28"/><circle className="stop-solid" cx="250" cy="28" r="5"/></g>
      <g data-tone="open"><path className="lane" d="M330 28V60Q330 72 342 72H480"/><circle className="stop" cx="480" cy="72" r="6"/><circle className="stop-solid" cx="480" cy="72" r="2.6"/></g>
    </svg>
  </section>;
}

export function WorkspaceCard({workspace,userId,onDetails}:{workspace:Workspace;userId:string;onDetails:(opener:HTMLButtonElement)=>void}) {
  const t=useT();
  const members=useMembers(userId,workspace.id);
  return <article className="workspace-card">
    <span className="workspace-tile" data-tone={tone(workspace.id)} aria-hidden="true"><Icon name="box"/></span>
    <div><h3><Link aria-label={t('workspaces.openNamed',{name:workspace.name})} href={`/workspaces/${workspace.id}/overview`}>{workspace.name}<LinkPending/></Link></h3><p>{t(roleKeys[workspace.role])} · {workspace.task_prefix}</p></div>
    <button type="button" className="icon-button" title={t('workspaces.details.view')} aria-label={t('workspaces.details.viewNamed',{name:workspace.name})} onClick={event=>onDetails(event.currentTarget)}><Icon name="more"/></button>
    <div className="workspace-card-footer">{members.items.length>0&&<AvatarGroup people={members.items.map(item=>({id:item.user.id,name:item.user.username,imageUrl:item.user.avatar_url}))} max={3} label={t('workspaces.membersOf',{name:workspace.name})}/>}<Icon name="arrowRight"/></div>
  </article>;
}
