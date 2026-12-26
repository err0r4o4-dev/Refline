import { Unavailable } from '@/components/unavailable';
import { WorkspaceScreen } from '@/features/workspace/workspace-screen';
import { loadProfile } from '@/lib/load-profile';

export default async function Workspaces() {
  const profile=await loadProfile();
  if (!profile||profile==='limited') return <Unavailable limited={profile==='limited'}/>;
  return <WorkspaceScreen initialProfile={profile}/>;
}
