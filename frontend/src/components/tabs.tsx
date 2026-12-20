'use client';

import type { KeyboardEvent,ReactNode } from 'react';
import { Icon,type IconName } from './icon';

type Tab<T extends string>={id:T;label:string;icon?:IconName};

// Arrow keys, Home and End move between tabs. Only the selected tab is in the tab order.
export function Tabs<T extends string>({name,label,tabs,value,onChange,children}:{name:string;label:string;tabs:readonly Tab<T>[];value:T;onChange:(id:T)=>void;children:ReactNode}) {
  function move(event:KeyboardEvent<HTMLDivElement>) {
    const index=tabs.findIndex(tab=>tab.id===value);
    const next=event.key==='ArrowRight'?(index+1)%tabs.length:event.key==='ArrowLeft'?(index-1+tabs.length)%tabs.length:event.key==='Home'?0:event.key==='End'?tabs.length-1:-1;
    if(next<0)return;
    event.preventDefault();onChange(tabs[next].id);
    document.getElementById(`${name}-tab-${tabs[next].id}`)?.focus();
  }
  return <>
    <div className="tabs" role="tablist" aria-label={label} onKeyDown={move}>{tabs.map(tab=><button key={tab.id} type="button" role="tab" id={`${name}-tab-${tab.id}`} aria-selected={tab.id===value} aria-controls={`${name}-panel`} tabIndex={tab.id===value?0:-1} onClick={()=>onChange(tab.id)}>{tab.icon&&<Icon name={tab.icon}/>}{tab.label}</button>)}</div>
    <div role="tabpanel" id={`${name}-panel`} aria-labelledby={`${name}-tab-${value}`}>{children}</div>
  </>;
}
