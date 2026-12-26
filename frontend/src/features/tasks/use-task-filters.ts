import { useSearchParams } from 'next/navigation';
import { startTransition,useOptimistic } from 'react';
import { changeTaskFilters,parseTaskFilters,type TaskFilters } from './task-filters';

// The URL holds the filters and the repository, so a reload or a shared link shows the same tasks.
export function useTaskFilters(mine:boolean) {
  const current=useSearchParams().toString();
  // Next.js reports the new URL in a transition. Until it ends, the hook shows its own latest change.
  const [shown,setShown]=useOptimistic(current);
  const params=new URLSearchParams(shown);
  const repositories=params.getAll('repository');
  function change(next:Partial<TaskFilters>,repository:string){
    // The location is current even before React renders the previous change.
    const {pathname,search}=window.location;
    const query=changeTaskFilters(search,next,repository,mine);
    if(query===new URLSearchParams(search).toString())return;
    startTransition(()=>{
      setShown(query);
      // Unlike the router, this does not render the page on the server again.
      window.history.replaceState(null,'',query?`${pathname}?${query}`:pathname);
    });
  }
  return {filters:parseTaskFilters(params,mine),repository:repositories.length===1?repositories[0]:'',change};
}
