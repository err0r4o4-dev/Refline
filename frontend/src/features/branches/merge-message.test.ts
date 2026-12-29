import { expect,it } from 'vitest';
import { draftChangeMessage,draftMergeTitle,draftPullRequestTitle,humanizeBranchName,isEnglishText } from './merge-message';

it('detects English printable ASCII text',()=>{
  expect(isEnglishText('Fix login redirect')).toBe(true);
  expect(isEnglishText('feat: REF-024 Add OAuth')).toBe(true);
  expect(isEnglishText('แก้ไขหน้าล็อกอิน')).toBe(false);
  expect(isEnglishText('Fix หน้าล็อกอิน')).toBe(false);
  expect(isEnglishText('12345')).toBe(false);
  expect(isEnglishText('   ')).toBe(false);
});

it('humanizes branch slugs into English phrases',()=>{
  expect(humanizeBranchName('feature/024-google-login')).toBe('Google login');
  expect(humanizeBranchName('fix/lag-fixbug-g')).toBe('Lag fixbug g');
  expect(humanizeBranchName('feature/auth/007_session_refresh')).toBe('Session refresh');
});

it('uses the task title when English and falls back to the branch slug when non-English',()=>{
  expect(draftPullRequestTitle({task_type:'feature',display_id:'REF-024',title:'Add Google login'},{branch_name:'feature/024-google-login'})).toBe('feat: REF-024 Add Google login');
  expect(draftPullRequestTitle({task_type:'feature',display_id:'REF-024',title:'เพิ่มระบบล็อกอินด้วย Google'},{branch_name:'feature/024-google-login'})).toBe('feat: REF-024 Google login');
  expect(draftPullRequestTitle({task_type:'hotfix',display_id:'REF-009',title:'แก้บั๊กด่วน'},{branch_name:'hotfix/009-token-expiry'})).toBe('fix: REF-009 Token expiry');
  expect(draftPullRequestTitle({task_type:null,display_id:'REF-012',title:'อัปเดตเอกสาร'},{branch_name:'docs/012-api-guide'})).toBe('REF-012 Api guide');
  expect(draftPullRequestTitle({task_type:'feature',display_id:'REF-024',title:'เพิ่มระบบล็อกอิน'},{branch_name:'feature/REF-024.2-google-login'})).toBe('feat: REF-024 Google login');
});

it('drafts merge commit titles from an English pull request title or falls back to English draft',()=>{
  const task={task_type:'feature' as const,display_id:'REF-024',title:'เพิ่มระบบล็อกอิน'};
  const branch={branch_name:'feature/024-google-login'};
  expect(draftMergeTitle(task,branch,'feat: REF-024 Custom English PR',57)).toBe('feat: REF-024 Custom English PR (#57)');
  expect(draftMergeTitle(task,branch,'feat: REF-024 Custom English PR (#57)',57)).toBe('feat: REF-024 Custom English PR (#57)');
  expect(draftMergeTitle(task,branch,'เพิ่มระบบล็อกอิน',57)).toBe('feat: REF-024 Google login (#57)');
  expect(draftMergeTitle(task,branch,null,57)).toBe('feat: REF-024 Google login (#57)');
});

it('summarizes commits and files in English and bounds long lists',()=>{
  const message=draftChangeMessage(
    {display_id:'REF-024'},
    {branch_name:'feature/024-google-login',base_branch:'main'},
    {
      commits:[
        {sha:'1'.repeat(40),title:'Add Google OAuth handler',author:'alice'},
        {sha:'2'.repeat(40),title:'Add callback tests',author:'bob'},
      ],
      files:[
        {path:'backend/auth.go',status:'modified',additions:40,deletions:2},
        {path:'frontend/login.tsx',status:'added',additions:25,deletions:0},
      ],
      total_commits:2,
      total_files:2,
      files_truncated:false,
    },
  );
  expect(message).toBe([
    'Task: REF-024',
    'Branch: feature/024-google-login -> main',
    '',
    'Summary of changes (2 commits, 2 files):',
    '- Add Google OAuth handler',
    '- Add callback tests',
    '',
    'Files changed:',
    '- backend/auth.go (+40, -2)',
    '- frontend/login.tsx (+25, -0)',
  ].join('\n'));

  const many=draftChangeMessage(
    {display_id:'REF-025'},
    {branch_name:'fix/025-bulk',base_branch:'main'},
    {
      commits:Array.from({length:20},(_,i)=>({sha:`${i}`.padStart(40,'0'),title:`Commit ${i+1}`,author:'dev'})),
      files:Array.from({length:12},(_,i)=>({path:`file-${i+1}.ts`,status:'modified',additions:1,deletions:1})),
      total_commits:25,
      total_files:12,
      files_truncated:true,
    },
  );
  expect(many).toContain('Summary of changes (25 commits, 12+ files):');
  expect(many).toContain('- ... and 10 more commits');
  expect(many).toContain('- ... and 2 more files');
  expect(many.length).toBeLessThanOrEqual(4000);
});

it('falls back to a simple English merge sentence without changes',()=>{
  expect(draftChangeMessage({display_id:'REF-024'},{branch_name:'feature/024-login',base_branch:'main'},null)).toBe(
    'Task: REF-024\nBranch: feature/024-login -> main\n\nMerge feature/024-login into main.',
  );
});
