'use client';

import Link from 'next/link';
import { useEffect,useId,useRef,useState,type ReactNode } from 'react';
import { Icon } from '@/components/icon';
import { LinkPending } from '@/components/link-pending';
import { useT } from '@/lib/i18n/provider';
import type { Workspace } from '../auth/api';
import { keepFocus } from './keep-focus';
import type { Section } from './sections';

export function WorkspaceSwitcher({items,current,id,section,onNavigate,children}:{items:Workspace[];current?:Workspace;id:string;section:Section;onNavigate?:()=>void;children?:ReactNode}) {
  const t=useT();
  const [open,setOpen]=useState(false);
  const container=useRef<HTMLDivElement>(null);
  const trigger=useRef<HTMLButtonElement>(null);
  const panelId=useId();
  const options=current&&!items.some(item=>item.id===current.id)?[current,...items]:items;
  useEffect(()=>{
    if(!open)return;
    function dismiss(event:PointerEvent){
      if(event.target instanceof Node&&!container.current?.contains(event.target))setOpen(false);
    }
    document.addEventListener('pointerdown',dismiss);
    return ()=>document.removeEventListener('pointerdown',dismiss);
  },[open]);
  return <div ref={container} className="workspace-switcher" onBlur={event=>{if(!event.currentTarget.contains(event.relatedTarget))setOpen(false);}} onKeyDown={event=>{if(open&&event.key==='Escape'){event.stopPropagation();setOpen(false);trigger.current?.focus();}}}>
    <button ref={trigger} type="button" className="workspace-switcher-trigger" aria-label={t('workspace.one')} data-label={current?.name??t('workspace.loading')} aria-expanded={open} aria-controls={panelId} onClick={()=>setOpen(value=>!value)}>
      <Icon name="box"/><span>{current?.name??t('workspace.loading')}</span><Icon name="chevron"/>
    </button>
    <div id={panelId} className="workspace-switcher-panel" hidden={!open}>
      <p className="workspace-switcher-label">{t('workspace.many')}</p>
      {options.map(item=><Link key={item.id} href={`/workspaces/${item.id}/${section}`} className="workspace-switcher-item" aria-current={item.id===id?'true':undefined} onNavigate={()=>{keepFocus(item.id,section);if(item.id===id){setOpen(false);onNavigate?.();}}}><span>{item.name}</span>{item.id===id?<Icon name="check"/>:<LinkPending/>}</Link>)}
      {open&&children&&<div className="workspace-switcher-members">{children}</div>}
    </div>
  </div>;
}
