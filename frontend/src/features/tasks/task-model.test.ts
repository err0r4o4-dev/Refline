import { describe,expect,it } from 'vitest';
import { compareTaskPosition } from './task-model';

describe('board ordering',()=>{
  it('compares bigint positions without losing precision',()=>{
    expect(compareTaskPosition({position:'9007199254740993',id:'a'},{position:'9007199254740992',id:'b'})).toBeGreaterThan(0);
    expect(compareTaskPosition({position:'8',id:'a'},{position:'8',id:'b'})).toBeLessThan(0);
  });
});
