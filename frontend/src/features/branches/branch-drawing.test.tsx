// @vitest-environment jsdom
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { cleanup,render } from '@testing-library/react';
import { afterEach,expect,it } from 'vitest';
import { BranchArt,BranchGlyph,type ArtState } from './branch-drawing';

afterEach(cleanup);
const states=['base','empty','planned','created','unopened','open','failed','conflict','unconfirmed','merged','gone'] as const satisfies readonly ArtState[];
const art=(state:ArtState)=>render(<BranchArt state={state} name="fix/001-login" base="main"/>).container;

it('hides every drawing from screen readers',()=>{
  for(const shape of ['out','back','base','gone'] as const)for(const tone of ['branch','open','merged','failed'] as const){
    const svg=render(<BranchGlyph tone={tone} shape={shape}/>).container.querySelector('svg')!;
    expect(svg.getAttribute('aria-hidden')).toBe('true');
    expect(svg.getAttribute('data-tone')).toBe(tone);
  }
  for(const state of states)expect(art(state).querySelector('svg')!.getAttribute('aria-hidden'),state).toBe('true');
});

it('draws the glyph and the icons like the mockup',()=>{
  const main=(shape:'out'|'back'|'base'|'gone')=>render(<BranchGlyph tone="branch" shape={shape}/>).container.querySelector('.glyph-main')!.getAttribute('d');
  expect([main('out'),main('back'),main('gone'),main('base')]).toEqual(['M1 2.6h26','M1 2.6h26','M1 2.6h26','M1 7h26']);
  const read=(...path:string[])=>readFileSync(join(process.cwd(),...path),'utf8');
  const rule=(css:string,selector:string)=>css.split('\n').find(line=>line.startsWith(`${selector} {`));
  const width=(line?:string)=>line?.match(/stroke-width: ([\d.]+)/)?.[1],stroke=(line?:string)=>line?.match(/stroke: ([^;]+)/)?.[1];
  const mockup=read('..','docs','mockups','overview-board.html'),lines=read('src','app','branch-lines.css'),globals=read('src','app','globals.css');
  expect(width(rule(mockup,'.icon'))).toBeTruthy();
  expect(width(rule(globals,'.icon'))).toBe(width(rule(mockup,'.icon')));
  expect(width(rule(lines,'.branch-glyph'))).toBe(width(rule(mockup,'.glyph')));
  expect(stroke(rule(lines,'.branch-glyph .glyph-main'))).toBe(stroke(rule(mockup,'.glyph .m')));
});

it('names its state, the branch and the base as text',()=>{
  const drawing=art('open');
  expect(drawing.querySelector('.branch-art-form')!.getAttribute('data-state')).toBe('open');
  expect(drawing.textContent).toBe('mainfix/001-login');
  expect([...drawing.querySelectorAll('[title]')].map(item=>item.getAttribute('title'))).toEqual(['main','fix/001-login']);
});

it('draws a circle on main only for a confirmed merge',()=>{
  for(const state of states)expect(art(state).querySelectorAll('[data-merged]').length,state).toBe(state==='merged'?1:0);
});

it('draws unconfirmed lines dashed',()=>{
  const solid=(state:ArtState)=>art(state).querySelectorAll('.lane:not([data-dash])').length;
  for(const state of ['planned','unconfirmed','gone','empty'] as const)expect(solid(state),state).toBe(0);
  for(const state of ['created','unopened','open','failed','conflict','merged'] as const)expect(solid(state),state).toBeGreaterThan(0);
  // Only the base line, without a branch.
  expect(art('base').querySelectorAll('.lane')).toHaveLength(0);
});

it('moves only what GitHub has just confirmed',()=>{
  for(const state of states)expect(art(state).querySelectorAll('[data-draw]').length,state).toBe(state==='created'||state==='merged'?1:0);
});
