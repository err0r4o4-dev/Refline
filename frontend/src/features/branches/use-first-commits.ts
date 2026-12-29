import { useQueryClient } from '@tanstack/react-query';
import { useActive } from '@/lib/use-active';
import type { PanelProps } from '../auth/api';
import { useMergeChecks } from '../tasks/use-merge-checks';
import type { BranchOperation } from './branch-operation';
import { awaitsGitHub,type KnownRepositories } from './branch-state';

// Looks for commits, merges and deletions of the shown branches on GitHub while the page is in use. The board has its own check, which also covers CI.
export function useFirstCommits({workspaceId,profile,onProfile,role,branches,repositories,paused=false}:PanelProps&{branches:BranchOperation[];repositories:KnownRepositories;paused?:boolean}) {
  const client=useQueryClient();
  const present=useActive();
  const waiting=branches.some(branch=>awaitsGitHub(branch,repositories)),user=profile.user.id;
  useMergeChecks({workspaceId,profile,onProfile,waiting,enabled:waiting&&present&&!paused&&role!=='viewer',
    onChanged:()=>{for(const key of ['branch-operations','tasks','activity'])void client.invalidateQueries({queryKey:[key,user,workspaceId]});}});
}
