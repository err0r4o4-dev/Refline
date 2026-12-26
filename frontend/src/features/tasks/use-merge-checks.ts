import { useEffect,useEffectEvent,useRef } from 'react';
import type { components } from '@/lib/api-types';
import { limited,limitedPause } from '@/lib/rate-limit';
import { api,withCurrentSession,type Profile } from '../auth/api';
import type { Task } from './task-model';

type MergeCheckRun=components['schemas']['MergeCheckRun'];
const interval=30_000;

// GitHub normally reports finished CI to the server. This asks the server to check too, in case a report is missing.
export function useMergeChecks({workspaceId,profile,onProfile,tasks,enabled,onChanged}:{workspaceId:string;profile:Profile;onProfile:(profile:Profile)=>void;tasks:Task[];enabled:boolean;onChanged:()=>void}) {
  const waiting=tasks.some(task=>task.status==='merged'&&!!task.merge_checks&&task.merge_checks!=='passed');
  // The earliest time of the next check. It outlives a pause, so opening and closing a dialog adds no requests.
  const next=useRef<{workspaceId:string;at:number}|null>(null);
  // A drag or dialog can start while the request runs, so the newest handler must receive the result.
  const changedNow=useEffectEvent(()=>onChanged());
  const check=useEffectEvent(async()=>{
    next.current={workspaceId,at:Date.now()+interval};
    try{
      const {changed}=await withCurrentSession(profile,onProfile,csrf=>api<MergeCheckRun>(`workspaces/${workspaceId}/merge-checks`,{method:'POST',csrf}));
      if(changed)changedNow();
    }catch(reason){
      // The board stays correct without this check, so an error shows no message.
      if(limited(reason))next.current={workspaceId,at:Date.now()+limitedPause};
    }
  });
  useEffect(()=>{
    if(!enabled)return;
    let timer:ReturnType<typeof setTimeout>|undefined,active=true;
    const due=()=>next.current?.workspaceId===workspaceId?next.current.at:null;
    function schedule(delay:number){timer=setTimeout(async()=>{
      if(document.hidden){schedule(interval);return;}
      await check();
      if(active&&waiting)schedule(Math.max(0,(due()??0)-Date.now()));
    },delay);}
    const at=due();
    if(at===null)schedule(0);
    else if(waiting)schedule(Math.max(0,at-Date.now()));
    return ()=>{active=false;clearTimeout(timer);};
  },[enabled,waiting,workspaceId]);
}
