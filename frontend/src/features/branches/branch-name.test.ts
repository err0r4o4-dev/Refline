import { expect,it } from 'vitest';
import { isSafeName,typedName } from './branch-name';

it.each([
  ['feature/REF-024-google-login',true],['feature/REF-024.2-token',true],['REF-024',true],['fix/login',true],
  ['feature/REF-024-Login',false],['feature/REF-024..2-login',false],['feature/REF-024.lock',false],['feature/login.2',false],
  ['feature/REF-024-',false],['REF-024/REF-024',false],['feature/REF-024.2;rm',false],['head',false],['refs/x',false],
])('checks %s',(name,safe)=>{expect(isSafeName(name)).toBe(safe);});

it.each([
  ['Feature/ref-024-Login','feature/REF-024-login'],['fix/REF-024.2-A','fix/REF-024.2-a'],['ref-024','REF-024'],
  ['fix/REF-0245-a','fix/ref-0245-a'],['fix/xref-024-a','fix/xref-024-a'],['fix/REF-025-a','fix/ref-025-a'],
])('writes %s as %s',(value,name)=>{expect(typedName(value,'REF-024')).toBe(name);});
