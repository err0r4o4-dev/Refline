import { usePages } from '@/lib/use-pages';
import type { BranchOperation } from './branch-operation';

// One request for the whole workspace, newest first. The key starts like the branches of one task, so a branch change refreshes both.
export function useWorkspaceBranches(workspaceId:string,userId:string,refresh:number|false=false,enabled=true) {
  return usePages<BranchOperation>(['branch-operations',userId,workspaceId,'all'],`workspaces/${workspaceId}/branches?limit=100`,enabled,refresh);
}
