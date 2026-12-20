'use client';

import Link from 'next/link';
import { useEffect,useId,useRef,useState } from 'react';
import { Avatar } from '@/components/avatar';
import { useT } from '@/lib/i18n/provider';
import { usePages } from '@/lib/use-pages';
import type { Member,PanelProps } from '../auth/api';

const max=4;

// Heading avatars for every Workspace section: pick one to read the name, "+N" opens the Members section.
export function WorkspaceMembers({workspaceId,profile}:Pick<PanelProps,'workspaceId'|'profile'>) {
  const t=useT();
  const members=usePages<Member>(['members',profile.user.id,workspaceId],`workspaces/${workspaceId}/members`);
  const [picked,setPicked]=useState<string|null>(null);
  const container=useRef<HTMLSpanElement>(null);
  const nameId=useId();
  useEffect(()=>{
    if(!picked)return;
    function dismiss(event:PointerEvent){
      if(event.target instanceof Node&&!container.current?.contains(event.target))setPicked(null);
    }
    document.addEventListener('pointerdown',dismiss);
    return ()=>document.removeEventListener('pointerdown',dismiss);
  },[picked]);
  if(!members.items.length)return null;
  const shown=members.items.slice(0,max);
  const rest=members.items.length-shown.length;
  const active=shown.find(item=>item.user.id===picked);
  return <span ref={container} className="member-stack" onKeyDown={event=>{if(picked&&event.key==='Escape'){event.stopPropagation();setPicked(null);}}}>
    <span className="avatar-group" role="group" aria-label={t('workspace.membersGroup')}>
      {shown.map(item=><button key={item.user.id} type="button" className="member-avatar" aria-label={item.user.username} aria-pressed={item.user.id===picked} aria-describedby={item.user.id===picked?nameId:undefined} onClick={()=>setPicked(value=>value===item.user.id?null:item.user.id)}>
        <Avatar id={item.user.id} name={item.user.username} imageUrl={item.user.avatar_url} decorative/>
      </button>)}
      {rest>0&&<Link className="member-more" href={`/workspaces/${workspaceId}/members`} aria-label={t('workspace.moreMembers',{count:rest})}><span className="avatar" aria-hidden="true">+{rest}</span></Link>}
    </span>
    {active&&<span id={nameId} className="member-name-pop" role="status">{active.user.username}</span>}
  </span>;
}
