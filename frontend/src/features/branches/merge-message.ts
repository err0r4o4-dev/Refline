import type { components } from '@/lib/api-types';
import type { Task } from '../tasks/task-model';
import type { BranchOperation } from './branch-operation';

type Changes=components['schemas']['MergeChanges'];

const maxTitleLength=256;
const maxMessageLength=4000;
const maxDraftCommits=15;
const maxDraftFiles=10;

export function isEnglishText(value:string):boolean {
  const trimmed=value.trim();
  return trimmed.length>0&&/^[\x20-\x7E]+$/.test(trimmed)&&/[A-Za-z]/.test(trimmed);
}

// Converts a branch slug such as "feature/REF-024.2-google-login" into "Google login".
export function humanizeBranchName(branchName:string):string {
  const segment=branchName.split('/').filter(Boolean).pop()??branchName;
  const withoutNumber=segment.replace(/^(?:[A-Z][A-Z0-9]{1,9}-)?\d+(?:\.\d+)?[-_]+/,'');
  const words=(withoutNumber||segment).replace(/[-_]+/g,' ').replace(/\s+/g,' ').trim();
  if(!words)return branchName.trim();
  return words[0].toUpperCase()+words.slice(1);
}

// Conventional Commits has no hotfix type and shortens feature. The other task types already match.
function taskPrefix(type:Task['task_type']):string {
  if(type==='feature')return 'feat: ';
  if(type==='hotfix')return 'fix: ';
  return type?`${type}: `:'';
}

export function draftPullRequestTitle(task:Pick<Task,'task_type'|'display_id'|'title'>,branch:Pick<BranchOperation,'branch_name'>):string {
  const summary=isEnglishText(task.title)?task.title.trim():humanizeBranchName(branch.branch_name);
  return `${taskPrefix(task.task_type)}${task.display_id} ${summary}`.trim().slice(0,maxTitleLength);
}

export function draftMergeTitle(
  task:Pick<Task,'task_type'|'display_id'|'title'>,
  branch:Pick<BranchOperation,'branch_name'>,
  pullRequestTitle?:string|null,
  pullRequestNumber?:number|null,
):string {
  const base=pullRequestTitle&&isEnglishText(pullRequestTitle)?pullRequestTitle.trim():draftPullRequestTitle(task,branch);
  if(!pullRequestNumber)return base.slice(0,maxTitleLength);
  const suffix=` (#${pullRequestNumber})`;
  if(base.endsWith(suffix))return base.slice(0,maxTitleLength);
  return `${base.slice(0,maxTitleLength-suffix.length).trimEnd()}${suffix}`;
}

export function draftChangeMessage(
  task:Pick<Task,'display_id'>,
  branch:Pick<BranchOperation,'branch_name'|'base_branch'>,
  changes?:Changes|null,
):string {
  const lines=[`Task: ${task.display_id}`,`Branch: ${branch.branch_name} -> ${branch.base_branch}`];
  if(!changes||changes.total_commits===0){
    lines.push('',`Merge ${branch.branch_name} into ${branch.base_branch}.`);
    return lines.join('\n').slice(0,maxMessageLength);
  }
  const commitWord=changes.total_commits===1?'commit':'commits';
  const fileCount=changes.files_truncated&&changes.total_files<=changes.files.length?`${changes.total_files}+`:String(changes.total_files);
  const fileWord=changes.total_files===1&&!changes.files_truncated?'file':'files';
  lines.push('',`Summary of changes (${changes.total_commits} ${commitWord}, ${fileCount} ${fileWord}):`);

  const shownCommits=changes.commits.slice(0,maxDraftCommits);
  for(const commit of shownCommits){
    const clean=commit.title.replace(/[\r\n]+/g,' ').trim();
    if(clean)lines.push(`- ${clean}`);
  }
  const remainingCommits=changes.total_commits-shownCommits.length;
  if(remainingCommits>0)lines.push(`- ... and ${remainingCommits} more ${remainingCommits===1?'commit':'commits'}`);

  if(changes.files.length>0){
    lines.push('','Files changed:');
    const shownFiles=changes.files.slice(0,maxDraftFiles);
    for(const file of shownFiles)lines.push(`- ${file.path} (+${file.additions}, -${file.deletions})`);
    const remainingFiles=changes.total_files-shownFiles.length;
    if(remainingFiles>0)lines.push(`- ... and ${remainingFiles} more ${remainingFiles===1?'file':'files'}`);
    else if(changes.files_truncated)lines.push('- ... and more files');
  }

  const text=lines.join('\n');
  return text.length<=maxMessageLength?text:text.slice(0,maxMessageLength).trimEnd();
}
