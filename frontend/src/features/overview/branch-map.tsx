'use client';

import Link from 'next/link';
import { useEffect,useRef,useState } from 'react';
import { useLocale,useT } from '@/lib/i18n/provider';
import { BranchGlyph } from '../branches/branch-drawing';
import { mergedAt } from '../branches/branch-state';
import { formatTimestamp } from '../tasks/task-model';
import { dayMs,lanePath,laneSpans,mapDays,type BranchMapData,type MapRow } from './map-rows';

export function BranchMap({data,incomplete,repositoriesIncomplete,workspaceId,now}:{data:BranchMapData;incomplete:boolean;repositoriesIncomplete:boolean;workspaceId:string;now:number}) {
  const t=useT();
  const base=`/workspaces/${workspaceId}`;
  const multipleRepos=new Set(data.groups.map(group=>group.repository.id)).size>1;
  return <>
    {data.groups.length?<div className="branch-timelines">
      {data.groups.map(({repository,baseName,rows})=><BranchTimeline key={`${repository.id}/${baseName}`} rows={rows}
        label={multipleRepos?`${repository.owner_name}/${repository.repo_name} · ${baseName}`:baseName}
        showMobileLabel={data.groups.length>1||baseName!==repository.default_branch} base={base} now={now}/>)}
    </div>:<Link className="map-note" href={`${base}/board`}>{t(incomplete||repositoriesIncomplete?'map.emptyLoaded':'map.empty')}</Link>}
    {(incomplete||data.more>0)&&<div className="map-notes">
      {incomplete&&<p>{t('map.incomplete')}</p>}
      {data.more>0&&<Link href={`${base}/branches`}>{t('map.more')}</Link>}
    </div>}
  </>;
}

function BranchTimeline({rows,label,showMobileLabel,base,now}:{rows:MapRow[];label:string;showMobileLabel:boolean;base:string;now:number}) {
  const t=useT();
  const {locale}=useLocale();
  const track=useRef<HTMLDivElement>(null);
  const [width,setWidth]=useState(0);
  const [hovered,setHovered]=useState<string|null>(null);
  const [focused,setFocused]=useState<string|null>(null);
  useEffect(()=>{
    if(!track.current||typeof ResizeObserver==='undefined')return;
    const observer=new ResizeObserver(([entry])=>setWidth(entry.contentRect.width));
    observer.observe(track.current);
    return ()=>observer.disconnect();
  },[]);
  const active=hovered??focused;
  const formatter=new Intl.DateTimeFormat(locale,{month:'short',day:'numeric'});
  const tickStep=width<210?7:width<420?4:2;
  const tickCount=Math.floor((mapDays-1)/tickStep);
  const ticks=Array.from({length:tickCount+1},(_,index)=>(tickCount-index)*tickStep);
  const height=48+38*rows.length;
  const spans=laneSpans(rows,width);
  const lanes=rows.map((row,index)=>({row,path:lanePath(row,index,width,spans[index]),x:spans[index].finish,y:row.end===null?67+38*index:36}));

  return <div className="branch-map">
      {showMobileLabel&&<code className="map-base-mobile" aria-hidden="true">{label}</code>}
      <div className="map-axis" aria-hidden="true">
        <code title={label}>{label}</code>
        <div ref={track} className="map-track"/>
      </div>
      {width>8&&<svg className="map-lines" aria-hidden="true" focusable="false" width={width} height={height}>
        {ticks.map(days=>{
          const x=(1-days/mapDays)*(width-8);
          return <g key={days}><path className="map-tick" d={`M${x} 36V${height}`}/>
            <text className="map-tick-label" x={x} y="14" textAnchor={days===0?'end':'middle'}>{days===0?t('activity.today'):formatter.format(now-days*dayMs)}</text>
          </g>;
        })}
        {[...lanes].reverse().map(({row,path})=><g key={row.branch.id} className="map-lane" data-tone={row.state.tone} data-dimmed={active!==null&&active!==row.branch.id||undefined}>
          <path className="map-halo" d={path}/><path className="lane" d={path}/>
        </g>)}
        <path className="main-line" d={`M0 36H${width-8}`}/>
        {lanes.map(({row,x,y})=><g key={row.branch.id} className="map-lane" data-tone={row.state.tone} data-dimmed={active!==null&&active!==row.branch.id||undefined}>
          <circle className={row.end===null||row.state.tone==='failed'?'stop':'stop-solid'} cx={x} cy={y} r={row.end===null?5.5:row.state.tone==='failed'?6.5:4}/>
          {row.end===null&&row.branch.pull_request?.state==='open'&&<circle className="stop-solid" cx={x} cy={y} r="2.4"/>}
          {row.state.tone==='failed'&&<path className="lane lane-cross" d={`M${x-2.2} ${y-2.2}l4.4 4.4m0-4.4l-4.4 4.4`}/>}
        </g>)}
      </svg>}
      <ul className="map-list" aria-label={t('map.base',{base:label})}>
        {rows.map(({branch,task,state,end})=>{const merged=mergedAt(branch);return <li key={branch.id}>
          <Link className="map-row" href={branch.task_archived||task?.archived_at?`${base}/branches`:`${base}/board?task=${encodeURIComponent(branch.task_id)}`}
            onPointerEnter={()=>setHovered(branch.id)} onPointerLeave={()=>setHovered(null)}
            onFocus={()=>setFocused(branch.id)} onBlur={()=>setFocused(null)}>
            <BranchGlyph tone={state.tone} shape={end===null?'out':'back'}/>
            <span className="map-name" title={branch.branch_name}>{task?<><code>{task.display_id}</code><b title={task.title}>{task.title}</b><span className="sr-only">{branch.branch_name}</span></>:<code>{branch.branch_name}</code>}</span>
            <span className="map-state" data-tone={state.tone}>{t(state.key,{number:state.number??0})}</span>
            <span className="sr-only">{t('map.created',{date:formatTimestamp(branch.created_at,locale)})}{merged&&` ${t('map.mergedAt',{date:formatTimestamp(merged,locale)})}`}</span>
          </Link>
        </li>;})}
      </ul>
    </div>;
}
