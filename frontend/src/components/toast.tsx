'use client';

import { useEffect,useId,useLayoutEffect,useState,useSyncExternalStore } from 'react';
import { useT } from '@/lib/i18n/provider';
import { Icon } from './icon';

type Tone='success'|'error';
type Toast={id:number;tone:Tone;message:string;slot?:string;leaving?:boolean};
// Dialogs that are open now, the top one last. Content behind a modal dialog cannot be clicked or announced, so toasts follow the top dialog.
type State={toasts:Toast[];dialogs:string[]};

const limit=3,duration=4000;
// Matches the exit transition of .toast in globals.css.
const exit=120;
const empty:State={toasts:[],dialogs:[]};
let state=empty;
let nextId=0;
const listeners=new Set<()=>void>();

function update(next:Partial<State>){state={...state,...next};listeners.forEach(listener=>listener());}
function subscribe(listener:()=>void){listeners.add(listener);return ()=>{listeners.delete(listener);};}
function add(tone:Tone,message:string,slot?:string){
  const toasts=[...state.toasts.filter(item=>!slot||item.slot!==slot),{id:nextId++,tone,message,slot}];
  // Errors need an answer, so an older success makes room first.
  if(toasts.length>limit)toasts.splice(Math.max(0,toasts.findIndex(item=>item.tone==='success'&&item.id!==nextId-1)),1);
  update({toasts});
}
function dismiss(id:number){
  update({toasts:state.toasts.map(item=>item.id===id?{...item,leaving:true}:item)});
  setTimeout(()=>update({toasts:state.toasts.filter(item=>item.id!==id)}),exit);
}

// A toast with a slot replaces the earlier one in the same slot. Successes leave on their own; errors stay until dismissed.
export const toast={
  success:(message:string,slot?:string)=>add('success',message,slot),
  error:(message:string,slot?:string)=>add('error',message,slot),
  clear:()=>update({toasts:[]}),
};

// Mounted once for the whole app.
export function Toaster() {
  const {toasts,dialogs}=useSyncExternalStore(subscribe,()=>state,()=>empty);
  return <ToastRegion toasts={dialogs.length?[]:toasts}/>;
}

// Mounted by each modal dialog.
export function DialogToaster() {
  const id=useId();
  const {toasts,dialogs}=useSyncExternalStore(subscribe,()=>state,()=>empty);
  useLayoutEffect(()=>{update({dialogs:[...state.dialogs,id]});return ()=>update({dialogs:state.dialogs.filter(item=>item!==id)});},[id]);
  return <ToastRegion toasts={dialogs.at(-1)===id?toasts:[]}/>;
}

// The region stays in the page while it is empty, because screen readers only announce changes to a region they already know.
function ToastRegion({toasts}:{toasts:Toast[]}) {
  return <div className="toast-region" aria-live="polite">{toasts.map(item=><ToastCard key={item.id} {...item}/>)}</div>;
}

function ToastCard({id,tone,message,leaving}:Toast) {
  const t=useT();
  const [hovered,setHovered]=useState(false);
  const [focused,setFocused]=useState(false);
  const waiting=tone==='error'||hovered||focused||leaving;
  useEffect(()=>{
    if(waiting)return;
    const timer=setTimeout(()=>dismiss(id),duration);
    return ()=>clearTimeout(timer);
  },[id,waiting]);
  // A tap also enters the element but may never leave it, so only a mouse holds the toast.
  return <div className="toast" data-tone={tone} data-leaving={leaving||undefined} onPointerEnter={event=>{if(event.pointerType==='mouse')setHovered(true);}} onPointerLeave={()=>setHovered(false)} onFocus={()=>setFocused(true)} onBlur={()=>setFocused(false)}>
    <Icon name={tone==='success'?'check':'info'}/><p>{message}</p>
    <button type="button" className="icon-button" disabled={leaving} onClick={()=>dismiss(id)}><Icon name="close"/><span className="sr-only">{t('toast.dismiss')}</span></button>
  </div>;
}
