'use client';

import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { usePages } from '@/lib/use-pages';
import type { Activity,PanelProps } from '../auth/api';

const actions:Record<string,string>={
  'repository.connected':'Repository connected','repository.disconnected':'Repository disconnected','repository.unavailable':'Repository became unavailable on GitHub','repository.available':'Repository available again',
  'member.role_changed':'Member role changed','member.removed':'Member removed','member.joined':'Member joined',
  'invitation.created':'Invitation created','invitation.revoked':'Invitation revoked','invitation.repository_access':'Repository access updated',
};
const outcomes={success:'Succeeded',failure:'Failed',pending:'Pending'} as const;

function details({metadata}:Activity):string {
  const text=(key:string)=>{const value=metadata[key];return typeof value==='string'?value:'';};
  return [text('username'),text('repository'),text('from')&&text('to')?`${text('from')} to ${text('to')}`:text('role')].filter(Boolean).join(' · ');
}

export function ActivityPanel({workspaceId,profile}:PanelProps) {
  const list=usePages<Activity>(['activity',profile.user.id,workspaceId],`workspaces/${workspaceId}/activity`);
  return <section aria-labelledby="activity-title">
    <div className="workspace-heading"><h1 id="activity-title">Activity</h1></div>
    {list.isPending && <p role="status">Loading activity…</p>}
    <RequestError error={list.error} onRetry={()=>list.refetch()}/>
    {list.isSuccess && list.items.length===0 && !list.hasNextPage && <div className="workspace-state"><h3>No activity to show</h3><p>Changes to repositories and members appear here.</p></div>}
    <ol className="item-list">{list.items.map(item=><li key={item.id}>
      <div><strong>{actions[item.action]??item.action}</strong><p className="item-meta">{[details(item),item.actor_id?'':'GitHub'].filter(Boolean).join(' · ')}</p></div>
      <p className="item-meta">{item.outcome!=='success' && <>{outcomes[item.outcome]} · </>}<time dateTime={item.created_at}>{new Intl.DateTimeFormat('en',{dateStyle:'medium',timeStyle:'short'}).format(new Date(item.created_at))}</time></p>
    </li>)}</ol>
    <LoadMore query={list}/>
  </section>;
}
