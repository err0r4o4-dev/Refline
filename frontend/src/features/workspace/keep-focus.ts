import { useEffect,useRef } from 'react';
import type { Section } from './sections';

// Another section or workspace replaces the whole page, and the focused link with it. The link records where it leads,
// and the new page takes the focus back.
let destination='';
const path=(id:string,section:Section)=>`${id}/${section}`;

export function keepFocus(id:string,section:Section) {destination=path(id,section);}

export function useKeptFocus(id:string,section:Section) {
  const main=useRef<HTMLElement>(null);
  useEffect(()=>{
    const kept=destination===path(id,section);
    destination='';
    if(!kept||document.activeElement!==document.body)return;
    const link=document.querySelector<HTMLElement>('.sidebar-nav [aria-current="page"]');
    link?.focus({preventScroll:true});
    // The sidebar is hidden on narrow screens, and its links appear only after the workspace has loaded.
    if(!link||document.activeElement!==link)main.current?.focus({preventScroll:true});
  },[id,section]);
  return main;
}
