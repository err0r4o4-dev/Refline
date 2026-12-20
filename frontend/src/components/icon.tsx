// Outline icons from the approved mockup in docs/mockups/index.html. They are decorative; controls carry their own names.
const paths={
  checkSquare:'M6 3h12a3 3 0 0 1 3 3v12a3 3 0 0 1-3 3H6a3 3 0 0 1-3-3V6a3 3 0 0 1 3-3ZM7 12l3 3 7-7',
  board:'M5 4h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2ZM9 4v16M15 4v16',
  activity:'M2 12h5l4-9 3 18 3-9h5',
  database:'M4 5a8 3 0 1 0 16 0 8 3 0 1 0-16 0v14c0 4 16 4 16 0V5M4 12c0 4 16 4 16 0',
  branch:'M3.5 4a2.5 2.5 0 1 0 5 0 2.5 2.5 0 1 0-5 0M15.5 5a2.5 2.5 0 1 0 5 0 2.5 2.5 0 1 0-5 0M3.5 20a2.5 2.5 0 1 0 5 0 2.5 2.5 0 1 0-5 0M6 7v10M18 8c0 5-4 7-12 7',
  users:'M7 7a3 3 0 1 0 6 0 3 3 0 1 0-6 0M3 21v-2a7 7 0 0 1 14 0v2M17 4a3 3 0 0 1 0 6M19 13a5 5 0 0 1 2 5v3',
  box:'m12 3 9 5v8l-9 5-9-5V8ZM3 8l9 5 9-5M12 13v8',
  menu:'M3 5h18M3 12h13M3 19h18',
  search:'M4 10.5a6.5 6.5 0 1 0 13 0 6.5 6.5 0 1 0-13 0M16 16l5 5',
  sun:'M8 12a4 4 0 1 0 8 0 4 4 0 1 0-8 0M12 2v2M12 20v2M2 12h2M20 12h2M5 5l1.5 1.5M17.5 17.5 19 19M5 19l1.5-1.5M17.5 6.5 19 5',
  plus:'M12 5v14M5 12h14',
  list:'M8 5h13M8 12h13M8 19h13M3 5h1M3 12h1M3 19h1',
  filter:'M3 4h18l-7 8v7l-4 2v-9Z',
  sort:'M7 20V4M3 8l4-4 4 4M17 4v16M13 16l4 4 4-4',
  close:'m6 6 12 12M18 6 6 18',
  edit:'m15 5 4 4M4 20l1-5L17 3l4 4L9 19Z',
  circle:'M4 12a8 8 0 1 0 16 0 8 8 0 1 0-16 0',
  priority:'M4 20v-5M12 20V9M20 20V3',
  user:'M8 7a4 4 0 1 0 8 0 4 4 0 1 0-8 0M4 21v-2a8 8 0 0 1 16 0v2',
  calendar:'M5 5h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2ZM7 3v4M17 3v4M3 11h18',
  chevron:'m6 9 6 6 6-6',
  check:'m5 12 5 5L20 7',
  tag:'M4 4h8l9 9-8 8-9-9ZM8 8h.01',
  signOut:'M9 4H5a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h4M15 8l4 4-4 4M19 12H9',
} as const;
export type IconName=keyof typeof paths;

export function Icon({name}:{name:IconName}) {
  return <svg className="icon" viewBox="0 0 24 24" aria-hidden="true" focusable="false"><path d={paths[name]}/></svg>;
}
