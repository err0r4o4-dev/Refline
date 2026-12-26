import { act } from '@testing-library/react';
import { startTransition,useEffect,useMemo,useState } from 'react';

// Stands in for useSearchParams of Next.js. Like the original, it follows the history in a transition.
const listeners=new Set<(search:string)=>void>();
const show=()=>act(()=>startTransition(()=>{for(const listener of listeners)listener(window.location.search);}));
const replaceState=window.history.replaceState.bind(window.history);
window.history.replaceState=(...input)=>{replaceState(...input);show();};
window.addEventListener('popstate',show);

export function useSearchParams(){
  const [search,setSearch]=useState(()=>window.location.search);
  useEffect(()=>{listeners.add(setSearch);return ()=>{listeners.delete(setSearch);};},[]);
  return useMemo(()=>new URLSearchParams(search),[search]);
}

export function resetURL(path='/'){replaceState(null,'',path);}
