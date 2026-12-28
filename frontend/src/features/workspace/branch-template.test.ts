import { readFileSync } from 'node:fs';
import { expect,it } from 'vitest';
import { templateExample,validTemplate } from './branch-template';

it('fills every placeholder in the example',()=>{
  expect(templateExample('team/{type}/{task_number}-{slug}')).toBe('team/feature/024-google-login');
  expect(templateExample('{type}/{task_id}-{slug}')).toBe('feature/REF-024-google-login');
});

it('accepts and rejects the same templates as the API',()=>{
  const source=readFileSync(new URL('../../../../backend/internal/workspace/policy_test.go',import.meta.url),'utf8');
  const lists=[...source.matchAll(/for _, value := range \[\]string\{(.*\{slug\}.*)\} \{/g)].map(([,list])=>[...list.matchAll(/(?:strings\.Repeat\("a", 65\) \+ )?"([^"]*)"/g)].map(([text,value])=>text.startsWith('strings')?'a'.repeat(65)+value:value));
  expect(lists).toHaveLength(2);
  expect(lists[1]).toContain('a'.repeat(65)+'/{task_number}-{slug}');
  expect(lists[0].filter(value=>!validTemplate(value))).toEqual([]);
  expect(lists[1].filter(validTemplate)).toEqual([]);
});
