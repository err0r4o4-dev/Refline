'use client';

import Link from 'next/link';
import { useEffect,useRef,useState } from 'react';
import { useLocale,useT } from '@/lib/i18n/provider';
import { BranchGlyph } from '../branches/branch-drawing';
import { formatTimestamp } from '../tasks/task-model';
import { dayMs,lanePath,mapDays,type BranchMapData } from './map-rows';

export function BranchMap({data,incomplete,repositoriesIncomplete,workspaceId,now}:{data:BranchMapData;incomplete:boolean;repositoriesIncomplete:boolean;workspaceId:string;now:number}) {
  const t=useT();
  const {locale}=useLocale();
  const track=useRef<HTMLDivElement>(null);
  const [width,setWidth]=useState(0);
  const [hovered,setHovered]=useState<string|null>(null);
  const [focused,setFocused]=useState<string|null>(null);
  const hasRows=data.rows.length>0;
  useEffect(()=>{
    if(!hasRows||!track.current||typeof ResizeObserver==='undefined')return;
    const observer=new ResizeObserver(([entry])=>setWidth(entry.contentRect.width));
    observer.observe(track.current);
    return ()=>observer.disconnect();
  },[hasRows]);
  const active=hovered??focused;
  const base=`/workspaces/${workspaceId}`;
  const formatter=new Intl.DateTimeFormat(locale,{month:'short',day:'numeric'});
  const tickStep=width<420?4:2;
  const ticks=Array.from({length:Math.floor(mapDays/tickStep)+1},(_,index)=>mapDays-index*tickStep);
  const height=48+38*data.rows.length;

  return <>
    {hasRows?<div className="branch-map">
      <div className="map-axis" aria-hidden="true">
        <code title={data.baseName??undefined}>{data.baseName??t('map.defaultBranch')}</code>
        <div ref={track} className="map-track">
          {width>8&&ticks.map(days=><span key={days} data-last={days===0||undefined} style={{left:`${(1-days/mapDays)*(width-8)}px`}}>{formatter.format(now-days*dayMs)}</span>)}
        </div>
      </div>
      {width>8&&<svg className="map-lines" aria-hidden="true" focusable="false" width={width} height={height}>
        <path className="map-main" d={`M0 36H${width-8}`}/>
        {[...data.rows].reverse().map((row,index)=>{
          const lane=data.rows.length-1-index;
          const path=lanePath(row,lane,width);
          return <g key={row.branch.id} className="map-lane" data-tone={row.state.tone} data-dimmed={active!==null&&active!==row.branch.id||undefined}>
            <path className="map-halo" d={path}/><path className="map-stroke" d={path}/>
            {row.end===null&&<circle className="map-node" cx={width-8} cy={67+38*lane} r={3}/>}
          </g>;
        })}
      </svg>}
      <ul className="map-list">
        {data.rows.map(({branch,task,state,end})=><li key={branch.id}>
          <Link className="map-row" href={branch.task_archived||task?.archived_at?`${base}/branches`:`${base}/board?task=${encodeURIComponent(branch.task_id)}`}
            onPointerEnter={()=>setHovered(branch.id)} onPointerLeave={()=>setHovered(null)}
            onFocus={()=>setFocused(branch.id)} onBlur={()=>setFocused(null)}>
            <span className="map-name">
              <BranchGlyph tone={state.tone} shape={end===null?'out':'back'}/>
              <span className="map-label">{task&&<b title={task.title}>{task.title}</b>}<code title={branch.branch_name}>{branch.branch_name}</code></span>
            </span>
            <span className="map-state" data-tone={state.tone}>{t(state.key,{number:state.number??0})}</span>
            <span className="sr-only">{t('map.created',{date:formatTimestamp(branch.created_at,locale)})}{branch.pull_request?.merged_at&&` ${t('map.mergedAt',{date:formatTimestamp(branch.pull_request.merged_at,locale)})}`}</span>
          </Link>
        </li>)}
      </ul>
    </div>:<Link className="map-note" href={`${base}/board`}>{t(incomplete||repositoriesIncomplete?'map.emptyLoaded':'map.empty')}</Link>}
    {(incomplete||data.more>0||data.otherBase>0)&&<div className="map-notes">
      {incomplete&&<p>{t('map.incomplete')}</p>}
      {data.more>0&&<Link href={`${base}/branches`}>{t('map.more')}</Link>}
      {data.otherBase>0&&<Link href={`${base}/branches`}>{t('map.otherBase',{count:data.otherBase})}</Link>}
    </div>}
  </>;
}
