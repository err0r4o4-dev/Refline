import type { ReactNode } from 'react';
import type { BranchTone } from './branch-state';

// A small sign beside a branch name: the line leaves the base branch, returns to it, is gone, or is the base branch itself.
export function BranchGlyph({tone,shape}:{tone:BranchTone;shape:'out'|'back'|'base'|'gone'}):ReactNode {
  return <svg className="branch-glyph" viewBox="0 0 28 14" data-tone={tone} aria-hidden="true" focusable="false">
    <path className="glyph-main" d={shape==='base'?'M1 7h26':'M1 2.6h26'}/>
    {shape==='out'&&<><path className="glyph-branch" d="M4 2.6l5 8.4h14"/><circle cx="24" cy="11" r="2.6"/></>}
    {shape==='back'&&<><path className="glyph-branch" d="M4 2.6l5 8.4h8l5-8.4"/><circle cx="22" cy="2.6" r="2.6"/></>}
  </svg>;
}

export type ArtState='base'|'empty'|'planned'|'created'|'unopened'|'open'|'failed'|'conflict'|'unconfirmed'|'merged'|'gone';
const tones:Record<ArtState,BranchTone>={base:'branch',empty:'branch',planned:'open',created:'open',unopened:'branch',open:'open',failed:'failed',conflict:'failed',unconfirmed:'branch',merged:'merged',gone:'failed'};
const out='M50 24V58Q50 70 62 70',back='M280 70H328Q340 70 340 58V24';

// Solid lines are confirmed by GitHub, dashed ones are planned, unconfirmed or gone.
function Lines({state}:{state:ArtState}):ReactNode {
  switch(state){
    case 'base':return null;
    case 'empty':case 'planned':case 'unconfirmed':return <><path className="lane" data-dash d={out+'H390'}/><circle className="stop" cx="390" cy="70" r="6"/></>;
    case 'gone':return <path className="lane" data-dash d={out+'H390'}/>;
    case 'created':return <><path className="lane" data-draw pathLength={1} d={out+'H390'}/><circle className="stop" cx="390" cy="70" r="6"/><circle className="stop-solid" cx="390" cy="70" r="2.6"/></>;
    case 'unopened':case 'open':case 'failed':return <><path className="lane" d={out+'H280'}/><path className="lane" data-dash d={back}/><circle className="stop" cx="280" cy="70" r="6"/>{state!=='unopened'&&<circle className="stop-solid" cx="280" cy="70" r="2.6"/>}</>;
    case 'conflict':return <><path className="lane" d={out+'H280'}/><circle className="stop" cx="280" cy="70" r="7"/><path className="lane lane-cross" d="M277.5 67.5l5 5m0-5l-5 5"/></>;
    case 'merged':return <><path className="lane" d={out+'H280'}/><path className="lane" data-draw pathLength={1} d={back}/></>;
  }
}

// What an action does to the base branch. The names are text, and the text of the form says the same as the lines.
export function BranchArt({state,name,base}:{state:ArtState;name:string;base:string}):ReactNode {
  return <div className="branch-art-form" data-state={state}>
    <svg viewBox="0 0 400 80" data-tone={tones[state]} aria-hidden="true" focusable="false">
      <Lines state={state}/>
      <path className="main-line" d="M2 24H398"/>
      {state==='merged'&&<circle className="stop stop-solid" data-merged cx="340" cy="24" r="6"/>}
    </svg>
    <code className="art-base" title={base}>{base}</code>
    {name&&<code className="art-name" title={name}>{name}</code>}
  </div>;
}
