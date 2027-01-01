// The Live Map, Builds, Library, Design and More screens, and the tabs that hold everything together.
(()=>{
const $=id=>document.getElementById(id),A=window.Android,T=new URLSearchParams(location.search).get('t');
const el=(tag,cls,...kids)=>{const e=document.createElement(tag);if(cls)e.className=cls;for(const k of kids.flat())if(k!=null&&k!==false)e.append(k);return e};
const btn=(cls,text,f,label)=>{const b=el('button',cls);b.type='button';if(typeof text==='string')b.textContent=text;else b.append(...[].concat(text));b.onclick=f;if(label)b.setAttribute('aria-label',label);return b};
const svg=d=>{const s=document.createElementNS('http://www.w3.org/2000/svg','svg');s.setAttribute('viewBox','0 0 24 24');s.setAttribute('aria-hidden','true');const p=document.createElementNS(s.namespaceURI,'path');p.setAttribute('d',d);s.append(p);return s};
const I={walk:'M13 6.200a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM12.500 8.500l-2 6M10.500 14.500l4 2.500 1 4.500M10.500 14.500L7 21.500M12.300 9L8 10.500v3M13 9.500l2 2.500 3 .5',eye:'M2.500 12S6 5.500 12 5.500 21.500 12 21.500 12 18 18.500 12 18.500 2.500 12 2.500 12zM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z',undo:'M4 9h10a5.500 5.500 0 0 1 0 11H8M4 9l4.500-4.500M4 9l4.500 4.500',turn:'M20 11a8 8 0 1 0-2.3 6M20 4v7h-7',cube:'M12 3 4 7.5v9L12 21l8-4.5v-9zM4 7.5l8 4.5 8-4.5M12 12v9',up:'M12 20V4M5 11l7-7 7 7',fit:'M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5',bin:'M5 7h14M10 7V4h4v3M7 7l1 13h8l1-13',grow:'M9 4H4v5M15 4h5v5M9 20H4v-5M15 20h5v-5',move:'M12 3v18M3 12h18M9 6l3-3 3 3M9 18l3 3 3-3M6 9l-3 3 3 3M18 9l3 3-3 3',plus:'M12 5v14M5 12h14',world:'M3 7l6-3 6 3 6-3v13l-6 3-6-3-6 3zM9 4v13M15 7v13',lib:'M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z',design:'M4 20l4-1L19 8l-3-3L5 16zM14 7l3 3',drop:'M12 3v12M7 10l5 5 5-5M4 20h16',one:'M4 9V4h16v5M4 15v5h16v-5M12 8v8M9 13l3 3 3-3',minus:'M5 12h14',file:'M6 3h8l4 4v14H6zM14 3v4h4',again:'M4 11a8 8 0 1 1 2.3 6M4 4v7h7',save:'M12 4v11M7 11l5 5 5-5M5 20h14',builds:'M4 20V9l5-3v14M9 20V4l6 3v13M15 20V10l5 3v7M3 20h18',more:'M4 7h16M4 12h16M4 17h16',folk:'M8.500 3h7v7h-7zM4 21v-4l3-3h10l3 3v4',back:'M15 5l-7 7 7 7',gear:'M4 7h9M17 7h3M4 17h3M11 17h9M15 4v6M9 14v6',pin:'M12 21s6.5-6 6.5-11a6.5 6.5 0 0 0-13 0c0 5 6.5 11 6.5 11zM12 12.2a2.3 2.3 0 1 0 0-4.6 2.3 2.3 0 0 0 0 4.6z',me:'M12 11.5a3.8 3.8 0 1 0 0-7.6 3.8 3.8 0 0 0 0 7.6zM4.5 20.5c.7-4 3.7-6 7.5-6s6.800 2 7.500 6',put:'M12 3v9M8 8.500l4 4 4-4M4 14v6h16v-6',edit:'M4 20l4-1L19 8l-3-3L5 16zM14 7l3 3',link:'M5 8h14v9H5zM9 21h6M12 17v4',plans:'M4 6h16M4 12h16M4 18h10',set:'M4 7h9M17 7h3M4 17h3M11 17h9M15 4v6M9 14v6',user:'M12 11.500a3.800 3.800 0 1 0 0-7.600 3.800 3.800 0 0 0 0 7.600zM4.500 20.500c.7-4 3.700-6 7.500-6s6.800 2 7.500 6',report:'M6 3h9l4 4v14H6zM9 11h7M9 15h7',help:'M9 9a3 3 0 1 1 4.200 2.700c-.8.4-1.200 1-1.200 1.800v.5M12 17.500h.01'};
const esc=n=>Number(n).toLocaleString('en-GB'),J=JSON.stringify,hd={'X-Token':T};
const post=async(p,b,raw)=>{let r;try{r=await fetch(p,{method:'POST',headers:hd,body:raw?b:b===undefined?undefined:J(b)}).then(x=>x.json())}catch(e){r={error:'MapDrop stopped answering. Close the app and open it again.'}}if(r.error)fault(r.error);await poll();return r};
let W=null,D=null,cat=null,tabNow='world',sel=0,note='',wantFor='',adding=null;

// ---- the first-launch screens
const intro=Intro({el,btn,svg,T,pick:c=>post('/w/conf',c),done:find=>{tab('world');if(find)consoleSheet()}});if(intro.on())intro.open('');

// ---- console names
const cname=()=>({xbox:'Xbox',ps5:'PS5',switch:'Switch'})[W&&W.console]||'console';
const paintNames=()=>{window.C=cname();document.querySelectorAll('.cn').forEach(e=>{if(e.textContent!==C)e.textContent=C})};

// ---- tabs
const HOME={design:'library',player:'cmd'};
function tab(t,who){
  if(tabNow==='player'&&t!=='player')cmds.closeOne();
  tabNow=t;if(t==='get'){libTab='get';t=tabNow='library'}for(const k of['world','builds','library','design','cmd','player','more'])$('t-'+k).hidden=k!==t;
  document.querySelectorAll('#tabs button').forEach(b=>b.setAttribute('aria-selected',String(b.dataset.t===(HOME[t]||t))));document.body.dataset.t=HOME[t]||t;$('c-say').hidden=true;
  if(t!=='world'){sel=0;man=''}if(t==='world'){aim=null;size();render()}if(t==='builds')builds();if(t==='library')library();if(t==='design')design();if(t==='cmd'){paintCons();cmds.tick()}if(t==='player'){paintCons();if(who)cmds.openOne(who)}if(t==='more')more();
}
window.goTab=tab;
window.goBack=()=>{if(intro.on())return intro.back();if(!$('full').hidden){if(!look.back())closeFull();return true}if(!$('sheet').hidden){shut();return true}if(tabNow==='world'&&Mg.on()){Mg.back();return true}if(tabNow==='world'&&Dr.on()){Dr.back();return true}if(tabNow==='world'&&Ar.on()){Ar.stop();render();return true}if(tabNow==='world'&&(sel||spot||man)){sel=0;man='';tellSpot();return true}if(HOME[tabNow]){tab(HOME[tabNow]);return true}if(tabNow!=='world'){tab('world');return true}return false};

// ---- faults and sheets
function fault(m){note=m;for(const e of document.querySelectorAll('.faults'))showFault(e)}
function showFault(e){
  const m=note||(W&&W.ai.error&&tabNow==='design'?W.ai.error:'')||(S&&S.error)||'';if(e.dataset.m===m)return;e.dataset.m=m;e.textContent='';if(!m)return;
  const [a,...b]=m.split('\n'),bx=el('div','fault',el('p','',a));bx.setAttribute('role','alert');if(b.length)bx.append(el('small','',b.join(' ')));
  if(/Copy report/.test(m))bx.append(btn('','Copy report',async ev=>{const t=await fetch('/report',{headers:hd}).then(r=>r.text());copy(t);ev.target.textContent='Copied. Paste it into the chat'}));
  bx.append(btn('','Dismiss',()=>{note='';post('/w/calm');fetch('/dismiss',{method:'POST',headers:hd});if(S)S.error='';fault('')}));e.append(bx);
}
const copy=t=>{if(A&&A.copy)A.copy(t);else navigator.clipboard&&navigator.clipboard.writeText(t)};
let onShut=null;
function sheet(title,...kids){
  intro.hide();shut();const h=el('div','top',el('h2','',...[].concat(title)),btn('shut','×',shut,'Close')),b=el('div','',h,...kids.flat().filter(Boolean));b.setAttribute('role','dialog');b.setAttribute('aria-label',h.firstChild.textContent);
  const f=el('div','faults');b.insertBefore(f,b.children[1]||null);$('sheet').append(b);$('sheet').hidden=false;showFault(f);return b;
}
sheet.onshut=f=>{onShut=f};
function shut(){if(onShut){const f=onShut;onShut=null;f()}$('sheet').textContent='';$('sheet').hidden=true}
$('sheet').onclick=e=>{if(e.target===$('sheet'))shut()};

// ---- 3D
const q=o=>Object.entries(o).filter(([,v])=>v!==''&&v!=null).map(([k,v])=>k+'='+encodeURIComponent(v)).join('&');
const look=Look({el,btn,svg,q,hd,copy,esc,I}),view3d=look.view3d,openFull=(a,o={})=>look.open(a,{...o,act:f=>S&&S.joined&&!W.on?goes(...f.world):null}),closeFull=look.close;

// ---- the map
const cv=$('mapc'),g=cv.getContext('2d'),tops=new Map(),near=new Map(),ZMAX=96;let cam={x:0,z:0,k:3},drag=null,ghost=null,fitted='',mapKey='',spot=null,asks=0,lastTap=0;
const toW=(px,py)=>[(px-cv.clientWidth/2)/cam.k+cam.x,(py-cv.clientHeight/2)/cam.k+cam.z];
function size(){const r=devicePixelRatio||1,w=cv.clientWidth*r|0,h=cv.clientHeight*r|0;if(w&&(cv.width!==w||cv.height!==h)){cv.width=w;cv.height=h;mapKey=''}}
const picture=(m,k,u,max)=>{let i=m.get(k);if(i){m.delete(k);m.set(k,i);return i}i=new Image();i.onload=()=>{i.ok=1;mapKey='';paintMap()};i.onerror=()=>m.delete(k);i.src=u;m.set(k,i);while(m.size>max)m.delete(m.keys().next().value);return i};
const topOf=it=>{const k=J(it.src)+it.rot;return picture(tops,k,'/w/top.png?'+q({t:T,src:J(it.src),rot:it.rot}),120)};
// Close up, the map swaps to pieces of 48 blocks a side, with 16 pixels to a block.
const PIECE=48,CLOSE=5.5,pieceOf=(it,x,z)=>{const k=J(it.src)+it.rot+':'+x+','+z;return picture(near,k,'/w/close.png?'+q({t:T,src:J(it.src),rot:it.rot,x,z}),40)};
// The player's own world, as the console shows it to Brickie, in squares of 128 blocks. A square's old picture stays up until the new one is ready.
const lands=new Map(),lit=()=>W&&W.live&&W.live.squares.length?W.live:null;
function landOf(l,x,z,v){
  const k=l.id+':'+x+','+z;let e=lands.get(k);if(!e){e={img:null,ver:-1,next:0};lands.set(k,e);if(lands.size>400)lands.delete(lands.keys().next().value)}
  if(e.ver!==v&&!e.next){const i=new Image();e.next=1;i.onload=()=>{e.img=i;e.ver=v;e.next=0;mapKey='';paintMap()};i.onerror=()=>{e.next=0;e.ver=v};i.src='/w/top.png?'+q({t:T,live:l.id,ox:x*128,oz:z*128,w:128,d:128,v})}
  return e.img;
}
const landPiece=(l,x,z,v)=>picture(near,l.id+':'+x+','+z+':'+v,'/w/close.png?'+q({t:T,live:l.id,ox:x*PIECE,oz:z*PIECE,w:PIECE,d:PIECE,x:0,z:0,v}),40);
// Pins slide to where a player is now, rather than jumping there each time the game says.
const seats=new Map(),calm=matchMedia('(prefers-reduced-motion:reduce)');let sliding=0;
const seat=(n,x,z)=>{const s=seats.get(n);return s?[s.x,s.z]:[x,z]};
function settle(l){
  const t0=performance.now(),now=new Set(),put=(n,x,z)=>{now.add(n);const s=seats.get(n);if(s&&s.tx===x&&s.tz===z)return;
    if(!s||calm.matches||Math.hypot(s.tx-x,s.tz-z)>48)seats.set(n,{x,z,tx:x,tz:z,t:t0,d:0});else Object.assign(s,{fx:s.x,fz:s.z,tx:x,tz:z,d:Math.max(150,Math.min(800,1.1*(t0-s.t))),t:t0})}; // a slide lasts as long as the last wait did, so they keep an even pace
  put('',l.me[0],l.me[2]);for(const p of l.players)if(p.x!=null)put(p.name,p.x,p.z);for(const n of seats.keys())if(!now.has(n))seats.delete(n);
  const go=()=>{const t=performance.now();let more=false;for(const s of seats.values())if(s.d){const k=Math.min(1,(t-s.t)/s.d);s.x=s.fx+(s.tx-s.fx)*k;s.z=s.fz+(s.tz-s.fz)*k;if(k<1)more=true;else s.d=0}mapKey='';paintMap();sliding=more&&tabNow==='world'&&!document.hidden?requestAnimationFrame(go):0};
  if(!sliding&&[...seats.values()].some(s=>s.d))sliding=requestAnimationFrame(go);
}
// follow asks where everyone is several times a second, while the Live Map is showing.
async function follow(){
  let wait=1000;if(tabNow==='world'&&!document.hidden&&lit()){wait=W.on?500:180;
    try{const r=await fetch('/w/where',{headers:hd}).then(r=>r.json()),l=lit();if(l&&r.id===l.id){const m=new Map(r.players.map(p=>[p.name,p]));l.me=r.me;for(const p of l.players){const q=m.get(p.name);if(q){p.x=q.x;p.y=q.y;p.z=q.z;if(q.old)p.old=true;else delete p.old}}settle(l);paintMap()}}catch(e){}}
  setTimeout(follow,wait);
}
const faces=new Map(),faceImg=p=>picture(faces,p.name+'/'+(p.ver||0),'/w/player/face.png?'+q({t:T,name:p.name,v:p.ver||0}),60);let pinAt=[];
// goes offers to send Brickie, or bring a player, to a block.
const them=()=>(W.live&&W.live.players||[]).map(p=>p.name);
async function travel(b,how,x,y,z,name){
  const lab=b.querySelector('span')||b,t=lab.textContent;b.disabled=true;lab.textContent='Teleporting';const r=await post('/w/go',{How:how,Name:name||'',X:x,Y:y,Z:z});b.disabled=false;lab.textContent=t;if(r.error)return 0;
  if(how!=='bring'&&W.live){const m=W.live.me;cam.x=m[0];cam.z=m[2];cam.k=Math.max(cam.k,3);mapKey='';paintMap()}lab.textContent=how==='bring'?'Done':'He\'s there';setTimeout(()=>{lab.textContent=t},1800);return 1}
const cmds=Commands({el,btn,svg,hd,J,sheet,shut,copy,cname,state:()=>S,join:()=>joinAct(),I,place:(p,f)=>Ar.place(p,f),pic:(p,o)=>p+'?'+q({t:T,...o}),goPlayer:n=>tab('player',n),openTab:t=>tab(t),world:()=>W,setMe:n=>setMe(n),show:p=>{shut();tab('world');cam={x:p.x,z:p.z,k:Math.max(4,cam.k)};mapKey='';if(p.who){man=p.who;render()}else tellSpot(p.x+.5,p.z+.5)}});
const Xt=Extra({el,btn,svg,hd,J,q,T,sheet,shut,I,esc,state:()=>S,world:()=>W,poll:()=>poll(),fault:t=>fault(t),cname,detail:o=>detail(o),wantFile:w=>pickFor(w),view3d,ver:()=>cat?cat.version:'',redo:async()=>{tops.clear();near.clear();topKey=listKey=moreKey=dockKey=mapKey='';fitted='';$('libs').dataset.k='';await poll();tab('more')}});
const Dr=Draw({el,btn,svg,hd,J,q,T,I,esc,state:()=>S,world:()=>W,poll:()=>poll(),paint:()=>{mapKey='';paintMap();render()},fault:t=>fault(t),open3d:(id,t)=>openFull({draw:id,v:id},{title:t}),lit:()=>lit(),
  joinBtn:()=>{if(!(S&&S.joined))return goBtn(joinAct());if(!W.liveOn)return btn('go','Switch Live on to build it',()=>$('livesw').click());const b=btn('go','Reading the land',()=>{});b.disabled=true;return b}});
// lines are what's been drawn on the plan and not built. showLine opens one on the map, ready to build.
const lines=()=>W&&W.world.lines||[],lineName=l=>'your '+Dr.nameOf(l).toLowerCase();
function showLine(id){const l=lines().find(l=>l.id===id);if(!l)return;const xs=l.ask.pts.map(p=>p[0]),zs=l.ask.pts.map(p=>p[1]),x=Math.min(...xs),z=Math.min(...zs);shut();Ar.stop();asks++;spot=null;man='';sel=0;tab('world');if(!lit()&&S&&S.joined&&!W.liveOn)$('livesw').click();fit({x:x-6,z:z-6,w:Math.max(...xs)-x+12,d:Math.max(...zs)-z+12});Dr.open(id)}
const Ar=Area({el,btn,svg,hd,J,sheet,shut,I,esc,state:()=>S,world:()=>W,poll:()=>poll(),paint:()=>{mapKey='';paintMap();render()},detail:o=>detail(o),view:b=>{tab('world');cam={x:(b[0]+b[2]+1)/2,z:(b[1]+b[3]+1)/2,k:Math.max(.5,Math.min(8,.6*Math.min(cv.clientWidth/(b[2]-b[0]+1),cv.clientHeight/(b[3]-b[1]+1))))};mapKey='';render()},tools:()=>cmds.ui,fault:t=>fault(t)});
// Two maps that overlap can be merged into one. mergeMaps opens the tool, for two on the plan or one that's been merged before.
const Mg=Merge({el,btn,svg,hd,J,q,T,I,esc,world:()=>W,poll:()=>poll(),paint:()=>{mapKey='';paintMap();render()},fault:t=>fault(t),open3d:(id,x,z)=>openFull({merge:id,v:id,sx:x,sz:z},{title:'The join'}),show:b=>{fit(b);paintMap()},picked:id=>{const i=W.world.items.find(i=>i.id===id);sel=id;mapKey=dockKey='';if(i)fit(i);render()}});
const isMap=it=>{const e=entryOf(it);return!!e&&e.kind==='map'&&e.from!=='Picture'},canMerge=(a,b)=>isMap(a)&&isMap(b);
function mergeMaps(o){shut();Ar.stop();Dr.stop();asks++;spot=null;man='';sel=0;if(tabNow!=='world')tab('world');(ghost?place():placing).then(()=>Mg.start(o))}
let aim=null; // where the next build goes, once a spot has been picked
let man=''; // the player picked on the map
function buildAt(x,z){asks++;spot=null;aim={x,z};if(libTab==='get')libTab='ready';tab('library')}
const goes=(x,y,z,few)=>el('div','three',btn('plain',few?'Send Brickie':'Send Brickie here',e=>travel(e.currentTarget,'go',x,y,z)),btn('plain',few?'Bring me':'Bring me here',e=>pickMe(e.currentTarget,n=>[ 'bring',x,y,z,n])),btn('plain','Build here',()=>{closeFull();buildAt(x,z)}));
// myself is the player holding the phone: the one they've said, or the only host.
const setMe=n=>post('/w/conf',{Me:n}),myself=()=>{const l=W.live&&W.live.players||[],h=l.filter(p=>p.host);return l.some(p=>p.name===W.me)?W.me:h.length===1?h[0].name:l.length===1?l[0].name:''};
function pickMe(b,f){const m=myself();if(m||!them().length){travel(b,...f(m));return}
  sheet('Which player are you?',el('p','say','MapDrop remembers this, so it only asks once.'),...them().map((n,i)=>opt(!i,n,'',async()=>{shut();await setMe(n);travel(b,...f(n))})))}
const addBtn=c=>btn(c,'Add a build',()=>{aim=null;if(libTab==='get')libTab='ready';tab('library')});
const meetMe=c=>btn(c||'plain','Bring Brickie to me',e=>pickMe(e.currentTarget,n=>['tome',0,0,0,n]));
function live3d(){const l=lit();if(!l)return;let x=spot?spot.x:cam.x,z=spot?spot.z:cam.z;const b=l.box;if(x<b[0]||x>b[2]||z<b[1]||z>b[3]){x=l.me[0];z=l.me[2]}
  const n=256,o=(c,a,e)=>16*Math.round(Math.max(a,Math.min(Math.max(a,e+1-n),c-n/2))/16),ox=o(x,b[0],b[2]),oz=o(z,b[1],b[3]);
  const w=Math.min(n,b[2]+1-ox),d=Math.min(n,b[3]+1-oz),m=l.me,mine=!spot&&Math.abs(m[0]-x)<64&&Math.abs(m[2]-z)<64;
  openFull({live:l.id,ox,oz,w,d,sx:Math.floor((mine?m[0]:x)-ox),sz:Math.floor((mine?m[2]:z)-oz),v:Date.now()},{title:'Your world',none:"Brickie hasn't read this part of your world yet. Bring him here, wait a few seconds, then try again."})}
let lawn=null;
function turf(X,Z){ // grass, close up
  if(!lawn){const c=document.createElement('canvas');c.width=c.height=64;const x=c.getContext('2d');let n=7;const rnd=()=>(n=(n*16807)%2147483647)/2147483647;for(let i=0;i<4096;i++){const v=rnd()*22-11;x.fillStyle=`rgb(${65+v},${104+v},${63+v*.8})`;x.fillRect(i%64,i>>6,1,1)}lawn=g.createPattern(c,'repeat')}
  const s=cam.k/16;lawn.setTransform(new DOMMatrix([s,0,0,s,X(0),Z(0)]));return lawn;
}
function fit(one){
  const l=one&&one.w?[one]:W?[...W.world.items,...lines().map(l=>{const a=l.ask.pts.map(p=>p[0]),b=l.ask.pts.map(p=>p[1]),x=Math.min(...a),z=Math.min(...b);return{x,z,w:Math.max(...a)-x+8,d:Math.max(...b)-z+8}})]:[];if(!l.length&&lit()&&cv.clientWidth){const m=W.live.me;cam={x:m[0],z:m[2],k:2.2};mapKey='';return}if(!l.length||!cv.clientWidth){cam={x:0,z:0,k:3};mapKey='';return}
  const a=[Math.min(...l.map(i=>i.x)),Math.min(...l.map(i=>i.z)),Math.max(...l.map(i=>i.x+i.w)),Math.max(...l.map(i=>i.z+i.d))];
  cam={x:(a[0]+a[2])/2,z:(a[1]+a[3])/2,k:Math.max(.12,Math.min(8,.8*Math.min(cv.clientWidth/(a[2]-a[0]),Math.max(120,cv.clientHeight-70)/(a[3]-a[1]))))};cam.z-=28/cam.k;mapKey='';
}
function paintMap(){
  if(tabNow!=='world'||!W||!cv.width)return;
  const items=W.world.items,L0=lit(),key=J([cam,sel,man,items,ghost,W.on,W.part,W.world.todo,cv.width,spot,L0,[...seats],Ar.key(),Dr.key(),Mg.key()]);if(key===mapKey)return;mapKey=key;
  const r=devicePixelRatio||1,w=cv.clientWidth,h=cv.clientHeight,snap=v=>Math.round(v*r)/r,X=x=>(x-cam.x)*cam.k+w/2,Z=z=>(z-cam.z)*cam.k+h/2,close=cam.k>=CLOSE;
  g.setTransform(r,0,0,r,0,0);g.imageSmoothingEnabled=cam.k*r<16;g.fillStyle=close?turf(X,Z):'#41683f';g.fillRect(0,0,w,h);
  const [x0,z0]=toW(0,0),[x1,z1]=toW(w,h),st=cam.k>1.6?16:cam.k>.4?64:256;
  const lines=(n,c)=>{g.strokeStyle=c;g.lineWidth=1;g.beginPath();for(let i=Math.ceil(x0/n)*n;i<x1;i+=n){const p=snap(X(i))+.5/r;g.moveTo(p,0);g.lineTo(p,h)}for(let i=Math.ceil(z0/n)*n;i<z1;i+=n){const p=snap(Z(i))+.5/r;g.moveTo(0,p);g.lineTo(w,p)}g.stroke()};
  if(L0)for(const [rx,rz,v] of L0.squares){const X0=snap(X(rx*128)),Z0=snap(Z(rz*128)),X1=snap(X(rx*128+128)),Z1=snap(Z(rz*128+128));if(X0>w||Z0>h||X1<0||Z1<0)continue;
    g.imageSmoothingEnabled=cam.k<1;const i=landOf(L0,rx,rz,v);if(i)g.drawImage(i,X0,Z0,X1-X0,Z1-Z0)}
  if(L0&&close){const vs=new Map(L0.squares.map(s=>[s[0]+','+s[1],s[2]]));for(let a=Math.floor(x0/PIECE);a*PIECE<x1;a++)for(let b=Math.floor(z0/PIECE);b*PIECE<z1;b++){let v=0;for(const [i,j] of [[0,0],[1,0],[0,1],[1,1]])v+=vs.get(Math.floor((a*PIECE+i*(PIECE-1))/128)+','+Math.floor((b*PIECE+j*(PIECE-1))/128))||0;if(!v)continue;
    const c=landPiece(L0,a,b,v);if(!c.ok)continue;g.imageSmoothingEnabled=cam.k*r<16;const sx=snap(X(a*PIECE)),sz=snap(Z(b*PIECE));g.drawImage(c,sx,sz,snap(X(a*PIECE+PIECE))-sx,snap(Z(b*PIECE+PIECE))-sz)}}
  lines(st,'rgba(12,30,24,.16)');lines(st*4,'rgba(12,30,24,.24)');
  if(items.length&&!close){g.fillStyle='#f4c553';g.beginPath();g.moveTo(X(0),Z(0)-7);g.lineTo(X(0)+5,Z(0));g.lineTo(X(0),Z(0)+7);g.lineTo(X(0)-5,Z(0));g.fill()}
  if(!W.on)for(const t of W.world.todo||[]){if(t.do!=='out'&&t.do!=='old')continue;const b=t.box;g.fillStyle='rgba(255,141,120,.16)';g.fillRect(X(b.X1),Z(b.Z1),(b.X2-b.X1+1)*cam.k,(b.Z2-b.Z1+1)*cam.k);g.setLineDash([4,4]);g.strokeStyle='#ff8d78';g.lineWidth=2;g.strokeRect(X(b.X1),Z(b.Z1),(b.X2-b.X1+1)*cam.k,(b.Z2-b.Z1+1)*cam.k);g.setLineDash([])}
  for(const it of items){ // where something was, if it's moving
    if(it.status==='moved'&&it.built){const b=it.built.Box;g.setLineDash([4,4]);g.strokeStyle='#ff8d78';g.lineWidth=1.5;g.strokeRect(X(b.X1),Z(b.Z1),(b.X2-b.X1+1)*cam.k,(b.Z2-b.Z1+1)*cam.k);g.setLineDash([])}
  }
  for(const it of items){
    const p=ghost&&ghost.id===it.id?ghost:it,i=topOf(it),px=X(p.x),pz=Z(p.z),pw=it.w*cam.k,pd=it.d*cam.k;if(px>w||pz>h||px+pw<0||pz+pd<0)continue;
    g.imageSmoothingEnabled=cam.k<1;
    const far=(a,b,c,d)=>{if(!i.ok)return;const u=i.width/it.w,v=i.height/it.d;g.drawImage(i,a*u,b*v,(c-a)*u,(d-b)*v,snap(X(p.x+a)),snap(Z(p.z+b)),snap(X(p.x+c))-snap(X(p.x+a)),snap(Z(p.z+d))-snap(Z(p.z+b)))};
    if(!i.ok){g.fillStyle='rgba(20,38,44,.4)';g.fillRect(px,pz,pw,pd)}
    if(!close)far(0,0,it.w,it.d);
    else for(let a=Math.max(0,Math.floor((x0-p.x)/PIECE));a*PIECE<it.w&&p.x+a*PIECE<x1;a++)for(let b=Math.max(0,Math.floor((z0-p.z)/PIECE));b*PIECE<it.d&&p.z+b*PIECE<z1;b++){
      const c=pieceOf(it,a,b),A0=a*PIECE,B0=b*PIECE,A1=Math.min(it.w,A0+PIECE),B1=Math.min(it.d,B0+PIECE);if(!c.ok){far(A0,B0,A1,B1);continue}
      g.imageSmoothingEnabled=cam.k*r<16;const sx=snap(X(p.x+A0)),sz=snap(Z(p.z+B0));g.drawImage(c,sx,sz,snap(X(p.x+A1))-sx,snap(Z(p.z+B1))-sz)}
    const on=it.id===sel;g.lineWidth=on?3:close?2:1.5;g.strokeStyle=on?'#fff':it.status==='built'?'rgba(140,207,120,.95)':'#f4c553';if(!on&&it.status!=='built')g.setLineDash([6,4]);
    if(on||!it.terrain||it.status!=='built')g.strokeRect(px,pz,pw,pd);g.setLineDash([]);
  }
  if(!Mg.on())for(const it of items){const p=ghost&&ghost.id===it.id?ghost:it;if(it.status==='built'&&p===it)continue;for(const o of crossing(it,p)){if(inside(it,o,p))continue;
    const a=X(Math.max(p.x,o.x)),b=Z(Math.max(p.z,o.z)),c=X(Math.min(p.x+it.w,o.x+o.w)),d=Z(Math.min(p.z+it.d,o.z+o.d));g.fillStyle='rgba(255,110,84,.42)';g.fillRect(a,b,c-a,d-b);g.lineWidth=2.5;g.strokeStyle='#ff8d78';g.strokeRect(a,b,c-a,d-b)}}
  if(cam.k>=14)lines(1,`rgba(8,20,16,${Math.min(.3,(cam.k-10)/70).toFixed(2)})`);
  if(cam.k>=9)lines(16,'rgba(8,20,16,.38)');
  const label=(t,x,y,f,c)=>{const tw=g.measureText(t).width;g.fillStyle=f;g.fillRect(x-tw/2-6,y,tw+12,19);g.fillStyle=c;g.fillText(t,x,y+3)};
  g.font='600 13px sans-serif-condensed,"Roboto Condensed",sans-serif';g.textAlign='center';g.textBaseline='top';
  if(!Mg.on())for(const it of items){const p=ghost&&ghost.id===it.id?ghost:it,pw=it.w*cam.k;if(pw<26&&it.id!==sel||close&&it.id!==sel||it.id===sel&&!W.on&&(frontOf(it)||Math.min(it.w,it.d)*cam.k<FINGER))continue;label(pw<90&&it.name.length>16&&it.id!==sel?it.name.slice(0,14)+'…':it.name,X(p.x)+pw/2,Z(p.z)+it.d*cam.k+4,'rgba(20,38,44,.86)','#e6f0ee')}
  if(L0){ // Brickie, then everyone else, each with their own face
    const inView=(a,b)=>a>-60&&b>-60&&a<w+60&&b<h+60,me0=seat('',L0.me[0],L0.me[2]),b0=[X(me0[0]),Z(me0[1])];
    if(inView(...b0)){const[a,b]=b0,d=5;g.fillStyle='#10222a';g.fillRect(a-17,b-12,34,24);[[-14,-9,12],[0,-9,14],[-14,1,7],[-5,1,12],[9,1,5]].forEach(([x,y,n],i)=>{g.fillStyle=i&1?'#e8a93c':'#ffc94d';g.fillRect(a+x,b+y,n-1,8)});label('Brickie',a,b+15,'rgba(16,34,42,.88)','#ffc94d')}
    pinAt=[];for(const p of L0.players)if(p.x!=null){const[px,pz]=seat(p.name,p.x,p.z),a=X(px),b=Z(pz);if(!inView(a,b))continue;const on=p.name===man,R=on?21:17,f=faceImg(p);pinAt.push([p.name,a,b-R-7]);
      g.fillStyle=on?'#ffc94d':p.old?'#7d9698':'#fff';g.beginPath();g.moveTo(a-6,b-9);g.lineTo(a+6,b-9);g.lineTo(a,b);g.fill();g.fillRect(a-R,b-2*R-7,2*R,2*R);g.fillStyle='#10222a';g.fillRect(a-R+2.5,b-2*R-4.5,2*R-5,2*R-5);
      if(f.ok){g.imageSmoothingEnabled=false;g.globalAlpha=p.old?.45:1;g.drawImage(f,a-R+3.5,b-2*R-3.5,2*R-7,2*R-7);g.globalAlpha=1}
      label(p.old?p.name+', last seen here':p.name,a,b+4,on?'#ffc94d':'rgba(16,34,42,.88)',on?'#1c1a08':p.old?'#aec7c8':'#eef6f3')}}
  gripAt=null;const picked=!W.on&&!Ar.on()&&!Dr.on()&&!Mg.on()&&items.find(i=>i.id===sel);if(picked)handles(picked,ghost&&ghost.id===sel?ghost:picked,X,Z,w,h,label);
  if(spot){const sx=X(spot.x),sz=Z(spot.z);g.lineWidth=5;g.strokeStyle='rgba(20,38,44,.8)';g.strokeRect(sx,sz,cam.k,cam.k);g.lineWidth=2.5;g.strokeStyle='#f4c553';g.strokeRect(sx,sz,cam.k,cam.k)}
  Dr.waiting(g,X,Z,cam.k,w,h,label);Dr.draw(g,X,Z,cam.k);Mg.draw(g,X,Z,cam.k);Ar.pins(g,X,Z,w,h,label);Ar.draw(g,X,Z);
  if(cam.k>=3&&(items.length||L0)){ // rulers along two edges: X along the bottom, Z down the side
    const n=[1,2,4,8,16,32].find(n=>n*cam.k>=44)||64,L=34,B=22;g.fillStyle='rgba(20,38,44,.86)';g.fillRect(0,0,L,h);g.fillRect(L,h-B,w-L,B);g.fillStyle='#bcd0d0';g.font='600 12px sans-serif-condensed,"Roboto Condensed",sans-serif';g.textBaseline='middle';
    for(let i=Math.ceil(x0/n)*n;i<x1;i+=n){const p=X(i+(n>1?0:.5));if(p>L+12&&p<w-12)g.fillText(i,p,h-B/2)}g.textAlign='right';for(let i=Math.ceil(z0/n)*n;i<z1;i+=n){const p=Z(i+(n>1?0:.5));if(p>66&&p<h-B-6)g.fillText(i,L-5,p)}
    g.fillStyle='#f4c553';g.textAlign='center';g.fillText('Z',L/2,h-B/2)}
}
// A finger covers about this many pixels, so anything thinner gets a handle beside it to drag by, however far out the map is.
const FINGER=44;let gripAt=null;
// frontOf says which way a picture on a wall faces, as steps along X and Z.
const frontOf=it=>{const e=it.src.kind==='lib'&&(W.library||[]).find(e=>e.id===it.src.id);return e&&e.from==='Picture'&&e.d===1&&e.h>1?[[0,1],[-1,0],[0,-1],[1,0]][it.rot&3]:null};
function handles(it,p,X,Z,w,h,label){
  const a=X(p.x),b=Z(p.z),c=a+it.w*cam.k,d=b+it.d*cam.k,wide=c-a>=d-b,lo=46,hi=w-84,x1=Math.max(a,lo),x2=Math.min(c,hi),z1=Math.max(b,20),z2=Math.min(d,h-30);if(c<0||a>w||d<0||b>h)return;
  const mx=Math.max(lo,Math.min(hi,(x1+x2)/2)),mz=Math.max(20,Math.min(h-30,(z1+z2)/2)),f=frontOf(it),tri=(...l)=>{g.beginPath();l.forEach(([x,z],i)=>i?g.lineTo(x,z):g.moveTo(x,z));g.closePath();g.lineWidth=4;g.strokeStyle='#14262c';g.stroke();g.fillStyle='#8fe07a';g.fill()};
  if(f){const[u,v]=f; // an arrow out of the side that shows the picture the right way round
    if(v){const z=v>0?d:b;tri([mx-9,z+v*5],[mx+9,z+v*5],[mx,z+v*16]);label('Front',mx,v>0?z+19:z-38,'rgba(20,38,44,.9)','#8fe07a')}
    else{const x=u>0?c:a;tri([x+u*5,mz-9],[x+u*5,mz+9],[x+u*16,mz]);label('Front',x+u*42,mz-9,'rgba(20,38,44,.9)','#8fe07a')}}
  if(Math.min(c-a,d-b)>=FINGER)return;
  let x=mx,z=mz,s; // behind a picture, or in front of its label if there's no room there
  if(wide){s=f&&f[1]<0?1:-1;if(s<0?b-42<84:d+42>h-28)s=-s;const o=f&&f[1]===s?64:42;z=s<0?b-o:d+o}else{s=f&&f[0]>0?-1:1;if(s<0?a-42<lo:c+42>hi+20)s=-s;const o=f&&f[0]===s?92:42;x=s<0?a-o:c+o}
  g.lineWidth=5;g.strokeStyle='#14262c';g.beginPath();g.moveTo(x,z);g.lineTo(wide?x:s<0?a:c,wide?(s<0?b:d):z);g.stroke();g.lineWidth=2.5;g.strokeStyle='#f4c553';g.stroke();
  const box=(n,q,col)=>{g.fillStyle=col;g.fillRect(x-n,z-n+q,2*n,2*n-2*q);g.fillRect(x-n+q,z-n,2*n-2*q,2*n)};box(22,5,'#14262c');box(19,4,'#f4c553');
  g.save();g.translate(x-12,z-12);g.lineWidth=2.2;g.lineCap=g.lineJoin='round';g.strokeStyle='#14262c';g.stroke(new Path2D(I.move));g.restore();gripAt={x,z};
}
const onGrip=(x,z)=>!!gripAt&&Math.abs(x-gripAt.x)<30&&Math.abs(z-gripAt.z)<30;
// about gives how far a finger is from a build on the map, with thin ones counted as wide as a finger.
const about=(it,x,z)=>{const a=PX(it.x),b=PZ(it.z),c=a+it.w*cam.k,d=b+it.d*cam.k,u=Math.max(0,(FINGER-(c-a))/2),v=Math.max(0,(FINGER-(d-b))/2);return x>=a-u&&x<=c+u&&z>=b-v&&z<=d+v?Math.hypot(Math.max(a-x,0,x-c),Math.max(b-z,0,z-d)):Infinity};
const thinAt=(x,z)=>W.world.items.filter(i=>!i.terrain&&(i.status!=='built'||!lit())&&Math.min(i.w,i.d)*cam.k<FINGER).map(i=>[about(i,x,z),i]).filter(e=>e[0]<Infinity).sort((a,b)=>a[0]-b[0]).map(e=>e[1])[0];
// place puts a build where it's been dragged or nudged to.
let later=0,placing=Promise.resolve();
function place(){
  clearTimeout(later);later=0;const p=ghost,i=p&&W.world.items.find(i=>i.id===p.id);dockKey='';$('tb-say').style.minHeight='';if(!i||i.x===p.x&&i.z===p.z){if(ghost===p)ghost=null;paintMap();render();return placing}
  i.x=p.x;i.z=p.z;return placing=placing.then(()=>post('/w/set',{ID:p.id,X:p.x,Z:p.z})).then(()=>{if(ghost===p)ghost=null;dockKey='';paintMap();render()});
}
// saidAt shows where it is while it's on the move. The bar keeps its height, as the map would shift under the finger if it didn't.
const saidAt=()=>{if(!ghost)return;const t=$('tb-say');if(!t.style.minHeight)t.style.minHeight=t.offsetHeight+'px';t.textContent=`X ${ghost.x}, Z ${ghost.z}`};
function nudge(dx,dz,n){
  const it=W&&!W.on&&W.world.items.find(i=>i.id===sel);if(!it)return;const p=ghost&&ghost.id===it.id?ghost:it,seen=v=>{const x=PX(v.x+it.w/2),z=PZ(v.z+it.d/2);return x>40&&x<cv.clientWidth-80&&z>40&&z<cv.clientHeight-40},was=seen(p);
  ghost={id:it.id,x:p.x+dx*n,z:p.z+dz*n};if(!was||!seen(ghost)){cam.x+=dx*n;cam.z+=dz*n}
  paintMap();saidAt();clearTimeout(later);later=setTimeout(place,450);
}
for(const [n,dx,dz] of [['north',0,-1],['west',-1,0],['east',1,0],['south',0,1]]){ // a tap is one block, and holding on goes faster and faster
  let on=0,up=0;const b=btn('n-'+n,svg(I.up),()=>{if(performance.now()-up>600)nudge(dx,dz,1)},'Move it '+n),end=()=>{if(on){clearInterval(on);on=0;up=performance.now()}};
  b.onpointerdown=e=>{e.preventDefault();b.setPointerCapture(e.pointerId);const t0=performance.now();up=t0;end();nudge(dx,dz,1);on=setInterval(()=>{const t=performance.now()-t0;up=performance.now();if(t>380)nudge(dx,dz,t<1700?1:t<3300?4:16)},70)};
  b.onpointerup=b.onpointercancel=b.onlostpointercapture=end;b.oncontextmenu=e=>e.preventDefault();$('nudge').append(b);
}
const zoomAt=(k,p)=>{p=p||[cv.clientWidth/2,cv.clientHeight/2];const [bx,bz]=toW(...p);cam.k=Math.max(.12,Math.min(ZMAX,cam.k*k));const [ax,az]=toW(...p);cam.x+=bx-ax;cam.z+=bz-az;paintMap()};
function glide(k,p){const still=matchMedia('(prefers-reduced-motion:reduce)').matches;let n=still?1:9;const f=k**(1/n),go=()=>{zoomAt(f,p);if(--n>0)requestAnimationFrame(go)};go()}
// A tap picks a tile. The buttons under the map then act on it.
const inLive=(l,x,z)=>l.squares.some(s=>s[0]===x>>7&&s[1]===z>>7);
async function tellSpot(x,z){
  const n=++asks;if(x==null){spot=null;render();return}
  x=Math.floor(x);z=Math.floor(z);const it=hit(x,z),l=lit(),live=l&&inLive(l,x,z);spot={x,z,item:it?it.id:0,name:live||it?'':'Open ground',y:null,on:live?l.id:''};sel=0;render();
  if(!live&&!it)return;
  try{const f=await fetch('/w/at?'+q(live?{live:l.id,ox:x&-16,oz:z&-16,w:16,d:16,x:x&15,z:z&15,y:'top'}:{item:it.id,x:x-it.x,z:z-it.z,y:'top'}),{headers:hd}).then(r=>r.json());if(n!==asks||!spot)return;
    spot={...spot,name:f.hit?f.name:it?'Grass':'Open ground',y:f.hit&&f.world?f.world[1]:null}}catch(e){if(n===asks&&spot)spot={...spot,name:'Open ground'}}
  render();
}
const hit=(x,z)=>{const l=[...W.world.items].reverse();return l.find(i=>!i.terrain&&x>=i.x&&z>=i.z&&x<i.x+i.w&&z<i.z+i.d)||l.find(i=>x>=i.x&&z>=i.z&&x<i.x+i.w&&z<i.z+i.d)};
const pts=new Map(),mid=()=>{const a=[...pts.values()];return a.length>1?[(a[0][0]+a[1][0])/2,(a[0][1]+a[1][1])/2,Math.hypot(a[0][0]-a[1][0],a[0][1]-a[1][1])]:[...a[0],0]};
const at=e=>{const b=cv.getBoundingClientRect();return[e.clientX-b.left,e.clientY-b.top]};
const PX=x=>(x-cam.x)*cam.k+cv.clientWidth/2,PZ=z=>(z-cam.z)*cam.k+cv.clientHeight/2;
cv.onpointerdown=e=>{if(!W)return;cv.setPointerCapture(e.pointerId);pts.set(e.pointerId,at(e));const m=mid(),[x,z]=toW(m[0],m[1]);if(Mg.on()){const one=pts.size===1;if(!one)Mg.lift(cam.k);drag={m,moved:one?0:99,item:null,x,z,join:one&&Mg.down(x,z,m[0],m[1],PX,PZ)};return}if(Dr.on()&&!W.on){const one=pts.size===1;if(!one)Dr.lift(cam.k);drag={m,moved:one?0:99,item:null,x,z,line:one&&Dr.down(x,z,m[0],m[1],PX,PZ)};return}if(Ar.on()){drag={m,moved:pts.size>1?99:0,item:null,x,z,area:pts.size===1&&Ar.grab(m[0],m[1],PX,PZ,x,z)};if(pts.size>1)Ar.drop();return}if(later)place();const it=W.world.items.find(i=>i.id===sel);
  drag={m,moved:0,item:!W.on&&pts.size===1&&it&&(onGrip(m[0],m[1])||about(it,m[0],m[1])<Infinity)?it:null,grip:onGrip(m[0],m[1]),x,z};if(pts.size>1){drag.item=null;ghost=null;drag.moved=99}};
cv.onpointermove=e=>{if(!pts.has(e.pointerId)||!drag)return;pts.set(e.pointerId,at(e));const m=mid(),dx=m[0]-drag.m[0],dy=m[1]-drag.m[1];if(drag.line){Dr.move(...toW(m[0],m[1]),cam.k);paintMap();return}if(drag.join){Mg.move(...toW(m[0],m[1]));paintMap();return}drag.moved+=Math.abs(dx)+Math.abs(dy);if(drag.moved<7)return;
  if(drag.area){Ar.pull(...toW(m[0],m[1]));paintMap();return}
  if(drag.item){const [x,z]=toW(m[0],m[1]);ghost={id:drag.item.id,x:Math.round(drag.item.x+x-drag.x),z:Math.round(drag.item.z+z-drag.z)};paintMap();saidAt();return}
  if(m[2]&&drag.m[2]){zoomAt(m[2]/drag.m[2],m)}
  cam.x-=dx/cam.k;cam.z-=dy/cam.k;drag.m=m;paintMap()};
const lift=async e=>{if(!pts.delete(e.pointerId)||!drag)return;const d=drag;if(pts.size){drag={...d,m:mid(),item:null,area:false,line:false,join:false,moved:99};return}drag=null;
  if(Mg.on()){if(d.join)Mg.lift(cam.k);else if(d.moved<7&&e.type==='pointerup')Mg.tap(...toW(d.m[0],d.m[1]),d.m[0],d.m[1],PX,PZ);mapKey='';paintMap();render();return}
  if(Dr.on()&&!W.on){if(d.line)Dr.lift(cam.k);mapKey='';paintMap();render();return}
  if(Ar.on()){Ar.drop();mapKey='';paintMap();render();return}
  if(d.item&&ghost){await place();return}if(d.grip&&d.moved<7)return;
  if(d.moved<7&&e.type==='pointerup'){const [x,z]=toW(d.m[0],d.m[1]),i=thinAt(d.m[0],d.m[1])||hit(x,z),t=performance.now(),twice=t-lastTap<320;lastTap=twice?0:t;if(twice&&!W.on){if(sel){sel=0;render()}glide(cam.k<CLOSE?Math.max(2.5,Math.min(7,9/cam.k)):2.2,[d.m[0],d.m[1]]);return}
    const who=pinAt.filter(p=>Math.abs(p[1]-d.m[0])<26&&Math.abs(p[2]-d.m[1])<30).sort((a,b)=>Math.hypot(a[1]-d.m[0],a[2]-d.m[1])-Math.hypot(b[1]-d.m[0],b[2]-d.m[1]))[0];if(who&&lit()&&!W.on){sel=0;asks++;spot=null;man=who[0];render();return}man='';
    const ln=!W.on&&Dr.at(d.m[0],d.m[1],PX,PZ,cam.k);if(ln){asks++;spot=null;sel=0;Dr.open(ln);return}
    const pl=Ar.placeNear(d.m[0],d.m[1],PX,PZ);if(pl){sel=0;tellSpot(pl.x+.5,pl.z+.5);return}
    if(i&&(i.status!=='built'||!lit())&&!W.on){asks++;spot=null;sel=i.id;render();return}sel=0;tellSpot(x,z)}};
cv.onpointerup=cv.onpointercancel=lift;
cv.addEventListener('wheel',e=>{e.preventDefault();zoomAt(Math.exp(-e.deltaY*.0015),at(e))},{passive:false});
new ResizeObserver(()=>{size();paintMap()}).observe(cv);
$('fit').onclick=()=>{fit();paintMap()};$('zin').onclick=()=>glide(2);$('zout').onclick=()=>glide(.5);
$('livesw').onclick=async()=>{const on=!W.liveOn;W.liveOn=on;$('livesw').setAttribute('aria-checked',String(on));asks++;spot=null;await post('/w/conf',{Live:on});mapKey='';render()};
let seen=0;$('who').onclick=()=>{const l=lit();if(!l)return;const a=[...l.players.filter(p=>p.x!=null).map(p=>[p.x,p.z,p.name]),[l.me[0],l.me[2],'']],[x,z,n]=a[seen++%a.length];cam={x,z,k:Math.max(3,cam.k)};mapKey='';if(!W.on&&!Ar.on()){sel=0;asks++;spot=null;man=n;render()}paintMap()};
const view3=()=>{const plan=()=>openFull({world:1,v:Date.now()},{title:W.world.name});if(!lit()){plan();return}if(!W.world.items.some(i=>i.status!=='built')){live3d();return}
  sheet('Which one?',opt(1,'Your world as it is now','What Brickie can see round this spot.',()=>{shut();live3d()}),opt(0,'With your builds finished','How it will look once everything is built.',()=>{shut();plan()}))};

// ---- what happens next, on the map and on the Builds tab
let dockKey='';
const mism=()=>S&&S.joined&&S.host&&W.world.host&&W.world.host!==S.host.world&&W.world.items.some(i=>i.built);
const dur=s=>s<90?'a minute':s<5400?`${Math.round(s/60)} minutes`:`${(s/3600).toFixed(1).replace('.0','')} hours`;
const left=p=>p.rate&&W.part&&W.part.steps?`about ${dur(W.part.steps*(1-W.part.share)/p.rate)} left`:'';
// areaWhy says what Area needs, as it works on blocks that are really there.
function areaWhy(){const j=S&&S.joined;
  sheet('Area works on your real world',el('p','','It clears, levels, fills, swaps and copies blocks that are already there, so Brickie has to be able to see them.'),!j?btn('go',`Join your ${cname()}`,()=>{shut();consoleSheet()}):!W.liveOn?btn('go','Switch Live on',()=>{shut();$('livesw').click()}):el('p','say','Brickie is still reading the land. Try again in a few seconds.'),btn('plain','Draw on the plan instead',()=>{shut();if(!Dr.on())$('drawb').click()}))}
function joinAct(){const h=S&&S.finding&&S.hosts||[];if(h.length===1)return{t:'Join '+(h[0].world||'the open world'),f:()=>joinW(h[0].id)};return{t:S&&S.finding?(h.length?'Pick your world':`Looking for your ${cname()}`):`Find my ${cname()}`,f:consoleSheet}}
function action(){ // the one yellow button
  const w=W.world,n=w.dirty,j=S&&S.joined;
  if(W.on)return{t:'Pause',f:()=>post('/pause'),stop:1};
  if(S&&S.busy)return{t:S.busy};
  const L=lines();
  if(!w.items.length&&!w.gone&&!L.length)return{t:'Choose something to build',f:()=>tab('library')};
  if(!n&&L.length)return j?{t:'Build '+lineName(L[0]),f:()=>showLine(L[0].id)}:joinAct();
  if(!n)return{t:'Everything is built',f:null};
  if(!j)return joinAct();
  const l=w.todo||[],fresh=l.every(t=>t.do==='new');return{t:w.paused?'Carry on':n===1?doing(l[0]):fresh?`Build all ${n}`:`See ${n} changes`,f:build};
}
const find=()=>fetch('/find',{method:'POST',headers:hd}).then(poll),joinW=id=>fetch('/join',{method:'POST',headers:hd,body:J({ID:id})}).then(poll);
// doing says what a waiting change is, in the words its button uses.
const doing=t=>t.do==='old'?'Check an old spot':({new:'Build ',finish:'Finish ',move:'Change ',out:'Take out '}[t.do]||'')+t.name;
const spanOf=b=>`X ${b.X1} to ${b.X2}, Z ${b.Z1} to ${b.Z2}`;
const leaveIt=t=>t.do==='new'?post('/w/remove',{ID:t.id}):post('/w/keep',{ID:t.id,N:t.n});
// planSheet lists everything a build is about to do, so nothing happens that wasn't asked for.
function planSheet(over,trust){
  const l=W.world.todo||[];if(!l.length){shut();return}
  sheet(l.length===1?doing(l[0])+'?':`${l.length} changes waiting`,el('p','say','Brickie does everything listed here. Take out anything you want left as it is in your world.'),el('div','gap',l.map(t=>el('div','todo',el('span','',el('b','',t.do==='old'?'Clear an old spot':doing(t)),el('small','',t.do==='old'?spanOf(t.box)+'. Something was moved or removed here, and MapDrop has no record of what.':(t.do==='finish'?'Stopped partway. ':'')+spanOf(t.box))),btn('chip',t.do==='new'?'Take it off':'Leave it',async()=>{await leaveIt(t);if((W.world.todo||[]).length)planSheet(over,trust);else{shut();render()}})))),
    el('p','say','Brickie keeps a copy first, so you can undo it.'),el('div','pair foot',btn('plain','Not now',shut),btn('go',l.length===1?'Do it':`Do all ${l.length}`,()=>build(over,trust,true))));
}
let ans={};const answer=o=>{ans={...ans,...o};note='';return post('/w/build',ans)};
const choose=l=>{const s=el('div','two');for(const [t,on,f] of l){const b=btn('plain pickb',t,f);b.setAttribute('aria-pressed',String(!!on));s.append(b)}return s};
const opt=(main,t,sub,f)=>btn('opt'+(main?' main':''),[el('b','',t),el('small','',sub)],f),begun=()=>W.world.items.some(i=>i.built)||W.world.gone;
function build(over,trust,ok){
  if(ghost){place().then(()=>build(over,trust,ok));return}
  if(mism()&&over!=='yes'){sheet('Is this the right world?',el('p','',`This map was built in "${W.world.host}", but you've joined "${S.host.world}".`),
    opt(1,'Build it all here',`Starts from the first step in "${S.host.world}".`,()=>afresh(true,true)),opt(0,'It\'s the same world, renamed','Carries on from where it stopped.',()=>{shut();build('yes',true)}),opt(0,'Start an empty map for this world','Keeps this map for the other world.',async()=>{shut();await post('/w/world',{Do:'new',Name:S.host.world});sel=0;tab('library')}));return}
  const l=W.world.todo||[];if(ok!==true&&over!==true&&!W.world.paused&&(l.length>1||l.some(t=>t.do==='old'||t.do==='out'))){planSheet(over,trust);return}
  if(over!==true)ans={};shut();sel=0;asks++;spot=null;answer({Over:over===true,Trust:!!trust||!!ans.Trust});
}
// afresh forgets how far a build got. In a new world nothing is there yet; in the same one everything is gone over again.
async function afresh(fresh,go){shut();const r=await post('/w/restart',{Fresh:fresh});if(r.error)return;sel=0;if(S&&S.joined&&go){note='';post('/w/build',{Over:false,Trust:false})}else{render();if(!(S&&S.joined))consoleSheet()}}
// stopSheet ends a paused build. What's finished counts as built, and what wasn't reached goes back to waiting.
function stopSheet(){sheet('Stop this build here?',el('p','','What Brickie has built stays in your world. Anything he hadn\'t started stays on your map, ready to build later.'),el('p','say','You can still undo what he built.'),el('div','pair foot',btn('plain','Keep it paused',shut),btn('go','Stop here',async()=>{shut();await post('/w/stop');render()})))}
function againSheet(){
  const n=W.world.items.length,it=n===1?'it':'them',part=W.world.paused&&W.part?Math.floor(100*W.part.share):0;
  sheet('Start again',el('p','say',(part?`This build stopped at ${part}%. `:'')+'Your map stays as it is here. Pick what Brickie should do in Minecraft.'),
    opt(1,'Build in a new world',`For a fresh Flat world, or if you deleted the old one. Starts from the first step.`,()=>{if(S&&S.joined)sheet('Is the new world open?',el('p','',`MapDrop is in "${S.host.world}" now. Is that the new world?`),btn('go','Yes, build here',()=>afresh(true,true)),btn('plain','No, let me switch worlds',async()=>{shut();await post('/w/restart',{Fresh:true});await fetch('/leave',{method:'POST',headers:hd});await poll();consoleSheet()}));else afresh(true)}),
    opt(0,'Build over it in the same world','Goes over everything from the first step. If it was built too high or too low, this puts it right.',()=>afresh(false,true)),
    opt(0,'Change it first',n===1?'Set the ground layer, turn it or move it. Then build.':'Move, turn or swap builds. Then build.',()=>{shut();if(n===1){const i=W.world.items[0];detail({src:i.src,name:i.name,item:i})}else{sel=0;tab('builds')}}),
    opt(0,`Take ${it} out of this world`,W.world.items.every(i=>!i.built||i.read)?'Takes out what was built and puts back what was there before. Your library keeps the maps.':W.world.flat?'Takes out what was built and puts back the ground your world started with. Your library keeps the maps.':'Clears the space. Your library keeps the maps.',async()=>{shut();sel=0;for(const i of[...W.world.items])await post('/w/remove',{ID:i.id});if(S&&S.joined)build(false,false,true);else render()}));
}
const paintCons=()=>document.querySelectorAll('.cons').forEach(c=>{const j=S&&S.joined,t=j?cname().replace(/^c/,'C')+' joined':'Join Console';c.className='chip cons'+(j?' on':'');if(c.lastChild.textContent!==t)c.lastChild.textContent=t});
const reportBtn=()=>btn('plain','Copy report',async ev=>{const b=ev.currentTarget,t=await fetch('/report',{headers:hd}).then(r=>r.text());copy(t);b.textContent='Copied. Paste it into the chat'});
let warned='';
function render(){
  if(!W)return;paintCons();if(W.live&&W.live.proof==='wrong'&&warned!==W.live.id){warned=W.live.id;fault("Some blocks don't match what the game says is there, so don't trust the Live Map yet.\nTap Copy report and paste it into the chat.")}
  if(tabNow==='builds'){builds();dropEdits();return}if(tabNow!=='world')return;
  $('wname').textContent=S&&S.joined&&S.host&&S.host.world?S.host.world:W.world.name;
  const fk=W.world.id+(W.world.items.length?1:lit()?W.live.id:0);if(fitted!==fk&&cv.clientWidth&&!Dr.on()&&!Mg.on()){fitted=fk;fit()}
  if(!W.world.items.some(i=>i.id===sel))sel=0;
  if(spot&&lit()&&spot.on!==W.live.id&&inLive(W.live,spot.x,spot.z)){tellSpot(spot.x,spot.z);return} // its land has only just arrived
  const b=$('blank'),j=S&&S.joined,L=W.liveOn,t=!L?'What goes in this world?':j?'Reading the land round Brickie':'Your world shows up here',sw=$('livesw');sw.setAttribute('aria-checked',String(!!L));
  b.hidden=!!(W.world.items.length||lines().length||lit()||spot||Dr.on()||Mg.on());if(!b.hidden&&b.dataset.k!==t){b.dataset.k=t;b.textContent='';b.append(el('span','big',t),el('p','',!L?'Tap a tile, then Build here, or tap Draw. Add as many maps as you like, then turn them, move them or change how deep they sit.':j?'This takes a few seconds.':`Join your ${cname()} to see it live. Or plan it now: tap a spot to build there, or tap Draw.`))}
  $('who').hidden=!lit();Mg.moved();$('areab').hidden=$('drawb').hidden=Mg.on();Dr.moved();$('drawb').setAttribute('aria-pressed',String(Dr.on()));{const b=$('snapb'),o=Dr.snapped();b.hidden=!Dr.on()||W.on;b.setAttribute('aria-pressed',String(o));b.lastChild.textContent=o?'Snap on':'Snap off'}$('undob').hidden=W.on||Mg.on()||!((W.undos||[]).length+(W.redos||[]).length);dropEdits();if(Ar.on()&&!lit())Ar.stop();$('areab').setAttribute('aria-pressed',String(Ar.on()));$('nudge').hidden=!sel||W.on||Ar.on()||Dr.on()||Mg.on()||!!decision();paintMap();document.querySelectorAll('#t-world .faults').forEach(showFault);tilebar();
}
const goBtn=(a,c)=>{const g=btn('go'+(a.stop?' stop':'')+(c||''),a.t,a.f||(()=>{}));g.disabled=!a.f;return g};
const goBtn2=a=>{const g=btn('plain',a.t,a.f||(()=>{}));g.disabled=!a.f;return g};
const act4=(ic,l,f,c)=>{const b=btn(c||'',[svg(I[ic]),el('span','',l)],f||(()=>{}));b.disabled=!f;return b};
const howFar=()=>{const p=W.progress,sh=Math.floor(100*(W.job?(p.total?p.done/p.total:0):W.part?W.part.share:0));return{sh,t:W.on?p.phase||'Getting ready':W.part&&W.part.details?'Every block is in. Signs, beds and plants are left to do.':`Paused at ${sh}%`,left:W.on?left(p):''}};
// The bar under the map never moves. Its four buttons act on whatever is picked, and are greyed out when there's nothing for them to do.
function tilebar(){
  const mg=Mg.on();$('tb-merge').hidden=!mg;if(mg){$('tb-draw').hidden=$('tb-area').hidden=$('tb-ask').hidden=$('tb-main').hidden=true;dockKey='';Mg.bar();return}
  const dr=Dr.on()&&!W.on;$('tb-draw').hidden=!dr;if(dr){$('tb-area').hidden=$('tb-ask').hidden=$('tb-main').hidden=true;dockKey='';Dr.bar();return}
  const ar=Ar.on()&&!W.on;$('tb-area').hidden=!ar;if(ar){$('tb-ask').hidden=$('tb-main').hidden=true;dockKey='';Ar.bar();return}
  const it=W.world.items.find(i=>i.id===sel),j=!!(S&&S.joined),l=W.live,on=W.on,a=action(),h=howFar(),busy=S&&(S.busy||S.running);
  const pm=man&&l&&l.players.find(p=>p.name===man);if(man&&!pm)man='';const key=J([lines().map(l=>[l.id,l.ask.kind]),it,pm&&[pm.name,pm.old,pm.ver,pm.x!=null],spot,W.places,j,W.liveOn,on,on?h:0,a.t,busy,W.ask,W.wary,W.twin,W.short,W.clash,W.steep,W.did,W.finished,W.world.todo,W.sunk,W.fresh,W.world.dirty,W.world.paused,W.world.items.length,l&&[l.got,l.waiting>0,l.proof,l.box,!!l.squares.length,them()],S&&[S.finding,S.hosts]]);if(key===dockKey)return;dockKey=key;
  const ask=!on&&decision();$('tb-ask').hidden=!ask;$('tb-main').hidden=!!ask;if(ask){$('tb-ask').replaceChildren(...ask);return}
  let mate=null;
  const own=spot&&W.world.items.find(i=>i.id===spot.item),n=$('tb-name'),say=$('tb-say'),x=$('tb-x'),b=l&&l.box;
  $('tb-meter').hidden=!on;$('tb-meter').firstChild.style.width=h.sh+'%';x.hidden=true;
  if(on&&!spot){n.textContent=h.t;say.textContent=h.sh+'% done'+(h.left?', '+h.left:'')}
  else if(pm){n.textContent=pm.name;say.textContent=pm.x==null?"Out of Brickie's sight.":`${pm.old?'Last seen at ':''}X ${Math.floor(pm.x)}, Y ${Math.floor(pm.y)}, Z ${Math.floor(pm.z)}`;x.hidden=false;x.textContent='Close';x.onclick=()=>{man='';render()}}
  else if(it){n.textContent=it.name;say.textContent=it.status==='moved'?'Your world stays as it is until you tap Change.':`${stat[it.status]}. ${it.w} by ${it.d}. Drag it, or nudge it with the arrows.`;x.hidden=it.status==='moved';x.textContent='Done';x.onclick=()=>{sel=0;render()};const hitting=it.status==='built'?[]:crossing(it).filter(o=>!inside(it,o));if(hitting.length){say.textContent=`It runs into ${hitting[0].name}, shown in red.`;x.hidden=false;x.textContent='Move it clear';x.onclick=()=>moveClear(it);mate=hitting.find(o=>canMerge(it,o))}}
  else if(spot){n.textContent=spot.name||'Looking';say.textContent=`X ${spot.x}, ${spot.y==null?'':`Y ${spot.y}, `}Z ${spot.z}${own?`, in ${own.name}`:''}`;const pl=W.places.find(p=>p.x===spot.x&&p.z===spot.z);if(pl)n.textContent=pl.name;if(pl&&!on){x.hidden=false;x.textContent='Edit place';x.onclick=()=>Ar.place(pl)}else if(own&&!on){x.hidden=false;x.textContent='Edit build';x.onclick=()=>editSheet(own.id)}}
  else if(W.did){n.textContent=W.did.undo?'Done':'Stopped';say.textContent=W.did.text}
  else if(W.finished){n.textContent='Finished';say.textContent='If it isn\'t what you wanted, tap Undo on the right.'}
  else if((W.world.todo||[]).some(t=>t.do==='new')&&j){const k=W.world.todo.filter(t=>t.do==='new');n.textContent=k.length===1?k[0].name+' isn\'t built yet':k.length+' builds aren\'t built yet';say.textContent='Tap '+(k.length===1?'it':'one')+' on the map to build it, or use the Builds tab.'}
  else if(lines().length&&lit()&&j){const L=lines();n.textContent=L.length===1?`Your ${Dr.nameOf(L[0]).toLowerCase()} isn't built yet`:L.length+' drawings aren\'t built yet';say.textContent=`Tap ${L.length===1?'it':'one'} on the map to build it, or use the Builds tab.`}
  else{n.textContent=!W.liveOn?'Planning without your world':!j?'See your world here':'Tap anywhere on the map';say.textContent=!W.liveOn?(W.world.items.length?'Tap a build to change it. Switch Live on to see your world.':'Add what you like, then join your world to build it.'):!j?`Open it on your ${cname()}, then join it from here.`:!l||!l.got?'Reading the land round Brickie.':!l.proof?`On the ${cname()}, pause and set Brickie to Operator.`:`Brickie can see ${esc(b[2]-b[0]+1)} by ${esc(b[3]-b[1]+1)} blocks${l.waiting?', and is still reading':''}.`}
  const acts=$('tb-acts'),go=$('tb-go');acts.hidden=!it&&!spot&&!j;
  if(it&&!on)acts.replaceChildren(act4('turn','Turn',()=>(ghost?place():placing).then(()=>post('/w/set',{ID:it.id,Rot:it.rot+1}))),act4('cube','3D view',()=>openFull({item:it.id,v:Date.now()},{title:it.name})),act4('edit','Edit',()=>editSheet(it.id)),act4('bin','Remove',()=>removeIt(it),'bad'));
  else if(pm&&!on){const free=!busy,mine=myself()===pm.name,say1=(b,t)=>{const s=b.querySelector('span'),o=s.textContent;s.textContent=t;setTimeout(()=>{s.textContent=o},1800)},tp=async(b,a,c)=>{b.disabled=true;const r=await fetch('/w/cmd',{method:'POST',headers:hd,body:J({Lines:[`/tp "${a}" "${c}"`]})}).then(r=>r.json()).catch(()=>({error:'MapDrop stopped answering.'}));b.disabled=false;const bad=r.error||(r.said||[]).find(x=>x.state==='bad');if(bad)fault(r.error||bad.text);else say1(b,'Done')},withMe=(b,f)=>{const m=myself();if(m)f(m);else sheet('Which player are you?',...them().map((n,i)=>opt(!i,n,'',async()=>{shut();await setMe(n);f(n)})))};
    acts.replaceChildren(act4('pin',mine?'This is you':'Go there',free&&!mine&&(e=>{const b=e.currentTarget;withMe(b,m=>tp(b,m,pm.name))})),act4('me','Bring here',free&&!mine&&(e=>{const b=e.currentTarget;withMe(b,m=>tp(b,pm.name,m))})),act4('brick','Send Brickie',free&&(e=>travel(e.currentTarget,'tome',0,0,0,pm.name))),act4('give','Give',free&&(()=>cmds.giveTo(pm.name))))}
  else{const p=spot,can=j&&!on&&!busy&&p&&p.y!=null;
    acts.replaceChildren(act4('pin','Send Brickie',can&&(e=>travel(e.currentTarget,'go',p.x,p.y,p.z))),act4('me','Bring me',can&&(e=>pickMe(e.currentTarget,n=>['bring',p.x,p.y,p.z,n]))),act4('flag','Save place',p&&!on&&p.y!=null&&(()=>Ar.place({name:'',x:p.x,y:p.y+1,z:p.z}))),act4('cube','See in 3D',(lit()||W.world.items.length)&&view3))}
  // Nothing is built from here unless it's the build that's picked, or one that was stopped partway.
  const w=W.world;let g;if(on||busy)g=goBtn(a);else if(w.paused)g=j?el('div','pair',meetMe('plain'),goBtn(a)):goBtn(a);
  else if(it&&it.status!=='built'){g=goBtn(j?{t:{new:'Build it',moved:'Change it',part:'Finish it'}[it.status],f:build}:joinAct());if(it.status!=='new')g=el('div','pair',btn('plain',it.status==='moved'?'Put it back':'Leave as it is',async()=>{await post('/w/keep',{ID:it.id});sel=0;render()}),g);else if(mate)g=el('div','pair',btn('plain','Merge them',()=>mergeMaps({a:mate.id,b:it.id})),g)}
  else if(pm)g=btn('go','See their items and armour',()=>tab('player',pm.name));
  else if(!lit()&&spot&&!j)g=el('div','pair',goBtn2(joinAct()),btn('go','Build here',()=>buildAt(spot.x,spot.z)));
  else if(!W.liveOn)g=spot?(b=>w.dirty||lines().length?el('div','pair',goBtn2(a),b):b)(btn('go','Build here',()=>buildAt(spot.x,spot.z))):w.items.length||lines().length?el('div','pair',addBtn('plain'),goBtn(a)):addBtn('go');
  else if(!j)g=el('div','pair',btn('plain','Plan first',()=>$('livesw').click()),goBtn(joinAct()));
  else g=el('div','pair',meetMe('plain'),spot&&spot.y!=null?btn('go','Build here',()=>buildAt(spot.x,spot.z)):addBtn('go'));
  go.replaceChildren(g);
}
// decision is what has to be settled before a build can go on, or null.
function decision(){
  if(W.sunk){const down=W.sunk.to>W.sunk.from,n=Math.abs(W.sunk.to-W.sunk.from);return[el('h2','',down?'This map is down in a hole':'This map is up in the air'),el('p','say',`The ground in this world is at Y ${W.sunk.to}, but the map was built at Y ${W.sunk.from}, ${n} blocks too ${down?'low':'high'}. Nothing has changed yet.`),opt(1,down?'Fill the hole and build at ground level':'Clear it and build at ground level','Goes over the whole map again.',()=>{note='';post('/w/build',{Level:true})}),opt(0,'Leave it at this height','Builds everything where it is now.',()=>{note='';post('/w/build',{Leave:true})})]}
  if(W.fresh)return[el('h2','','This is a different world'),el('p','say',`MapDrop started these builds in another world${W.world.host?`, "${W.world.host}"`:''}. Nothing has been built in this one yet.`),el('div','goes',btn('go','Build it all here',()=>afresh(true,true)),btn('plain','Carry on anyway',()=>build(false,true)))];
  if(W.steep){const s=W.steep,rise=s.high-s.low,wet=s.wet>45,go2=async o=>{const r=await post('/w/steep',{ID:s.id,...o});if(!r.error)build(false,false,true)};
    return[el('h2','',wet?`${s.name} is going in water`:`${s.name} is on steep ground`),el('p','say',wet?`About ${s.wet}% of that spot is under water. Brickie would fill it in and build at Y ${s.y}. Nothing has been touched yet.`:`The land there goes from Y ${s.low} to Y ${s.high}, a difference of ${rise} blocks. Brickie would cut into the high side, build up the low side and slope the land to meet it, at Y ${s.y}. Nothing has been touched yet.`),
      s.near?opt(1,wet?'Move it to dry, level ground':'Move it to flatter ground',`There's a good spot ${s.far} blocks away.`,async()=>{const r=await post('/w/steep',{ID:s.id,Move:true,X:s.x,Z:s.z});if(!r.error)showOnMap(s.id)}):null,
      opt(!s.near,'Let me move it myself','Shows it on the Live Map, so you can drag it.',async()=>{await post('/w/calm');showOnMap(s.id)}),opt(0,'Build it there',"You can undo it, and the land goes back as it was.",()=>go2({Move:false}))].filter(Boolean)}
  if(W.short){const s=W.short,it=W.world.items.find(i=>i.id===s.id),go2=async o=>{if(!it)return;const r=await post('/w/set',{ID:it.id,Src:{...it.src,...o}});if(!r.error)build(false,false,true)};
    return[el('h2','',`${s.name} goes deeper than this world`),el('p','say',`It has things built ${s.down} layers below ground. This world has room for ${s.room}. Nothing has been touched yet.`),
      opt(1,s.fits?'Raise it on a hill':'Raise it',`Goes up ${s.lift} blocks, so everything fits. ${s.fits?'The ground slopes up to meet it.':"It's too big for a slope, so it gets steep sides."}`,()=>go2({raise:true,trim:false})),
      opt(0,'Leave out the deep part',`Builds the top ${s.room} layers below ground, and everything above.`,()=>go2({trim:true,raise:false})),
      opt(0,'Use a deeper world',`Make a new flat world with the Overworld preset, which has room for about 62.`,async()=>{await post('/w/calm');sheet('A deeper flat world',el('ol','',[`On the ${cname()}, make a new world and choose Flat.`,'Pick the Overworld preset. It has grass on top, with about 62 layers under it.','Turn on cheats and Visible to LAN players, then open it.','Join it from here and build again.'].map(t=>el('li','',t))),btn('go','Got it',shut))})]}
  if(W.clash){const c=W.clash,it=W.world.items.find(i=>i.id===c.id),many=(c.more?'more than ':'')+esc(c.n)+(c.n===1&&!c.more?' block':' blocks'),go2=async move=>{const r=await post('/w/apart',{ID:c.id,With:c.with,Move:move});if(r.error)return;if(move){sel=c.id;showOnMap(c.id)}build(false,false,true)},dx=it?c.x-it.x:0,dz=it?c.z-it.z:0,way=[dx&&`${esc(Math.abs(dx))} ${dx>0?'east':'west'}`,dz&&`${esc(Math.abs(dz))} ${dz>0?'south':'north'}`].filter(Boolean).join(' and ');
    return[el('h2','',`${c.name} runs into ${c.other}`),el('p','say',`Built where it is, ${c.loses===c.name?c.other:c.name} would replace ${many} of ${c.loses}. Nothing has been touched yet.`),
      c.clear?opt(1,`Move ${c.name} clear, then build`,`Shifts it ${way||'a little'}, so both stay whole.`,()=>go2(true)):null,
      opt(!c.clear,'Let me move it myself','Shows it on the Live Map, so you can drag it.',async()=>{await post('/w/calm');showOnMap(c.id)}),it&&W.world.items.some(i=>i.id===c.with&&canMerge(it,i))?opt(0,'Merge the two maps','Draws the land into one and carries paths across. You see it first.',async()=>{await post('/w/calm');mergeMaps({a:c.with,b:c.id})}):null,opt(0,'Build it there anyway','For when you mean it. You can undo it.',()=>go2(false))].filter(Boolean)}
  if(W.wary){const w=W.wary,l=w.names||[],nm=l.length>1?l.slice(0,-1).join(', ')+' and '+l.at(-1):l[0]||'',stop=async()=>{for(const t of(W.world.todo||[]).filter(t=>t.do!=='new'&&t.do!=='finish').reverse())await leaveIt(t);await post('/w/calm')};
    if(!w.n)return[el('h2','','MapDrop can\'t see what\'s there'),el('p','say',`So it can't check, or keep a copy to undo with.${nm?` This is where ${nm} stands.`:''} Nothing has been touched. Bring Brickie to that part of your world, then try again.`),el('div','goes',btn('go','Leave it all alone',stop),btn('plain bad','Clear it anyway',()=>answer({Clear:true})))];
    return[el('h2','','Something else is here now'),el('div','warnbox',el('p','',`This would clear ${(w.boxes||[]).map(spanOf).join('; ')}${nm?`, where MapDrop put ${nm}`:''}. ${esc(w.n)} blocks there ${w.old&&!nm?"aren't on this plan":"aren't MapDrop's"}. Nothing has been touched.`),w.chests?el('p','',`${w.chests>1?`${w.chests} chests or other containers are`:'A chest or other container is'} among them. Undo can't bring back what's inside.`):null),
      opt(1,'Leave those blocks alone',nm?`Takes out only what Brickie built for ${nm}.`:'Nothing there gets cleared.',()=>answer({Keep:true})),opt(0,'Cancel','Everything stays as it is.',stop),opt(0,'Clear all of it','Brickie keeps a copy, so you can undo it.',()=>answer({Clear:true}))]}
  if(W.ask&&W.ask.length){const l=W.ask,t=W.twin,nm=l.length>1?l.slice(0,-1).join(', ')+' and '+l.at(-1):l[0],chest=W.kept&&W.chests?el('p','',`${W.chests>1?`${W.chests} chests or other containers are`:'A chest or other container is'} where ${nm} will go. Undo brings back the blocks, but not what's inside, so empty ${W.chests>1?'them':'it'} first.`):null,off=()=>post('/w/calm');
    if(t)return[el('h2','',`Part of ${t.name} is already here`),el('p','say',`It lines up at X ${t.x}, Z ${t.z}, with ${esc(t.missing)} bare columns to fill.`),opt(1,'Fill in only what\'s missing','Everything still standing stays as it is, changes you made by hand included.',()=>answer({Mend:true})),opt(0,'Build all of it where I put it','Goes over whatever is there. You can undo it.',()=>answer({Over:true})),opt(0,'Not now','Nothing changes.',off)];
    if(chest)return[el('div','warnbox',chest),el('div','two',btn('plain','Not yet',off),btn('go','Build it',()=>answer({Over:true})))];
    return[el('div','warnbox',el('p','',`There's something where ${nm} would go, and MapDrop can't read that part of your world. It can't keep a copy, so you couldn't undo this.`)),el('div','two',btn('plain','Not now',off),btn('plain bad','Build over it',()=>answer({Over:true})))]}
  return null;
}
function showOnMap(id){const i=W.world.items.find(i=>i.id===id);shut();asks++;spot=null;sel=id;tab('world');if(i){fit(i);render()}}

// ---- the Builds tab: what's going in, how far it's got, and the button that does it
let topKey='',listKey='';
// picOf is a build's picture: the drawing from the Library, or how it looks from above.
const picOf=it=>{const i=el('img'),s=it.src;i.alt='';i.loading='lazy';if(s.kind==='preset')i.src='/thumb/'+s.id+'.webp?t='+T;else if(s.kind==='biome')i.src='/thumb/b-'+s.id+'.webp?t='+T;else{i.src='/w/top.png?'+q({t:T,src:J(s),rot:it.rot,pic:1});i.className='map'}return i};
let heroKey='',hero=null;
// heroCard shows the build that's going up. Its picture fills with colour from the ground as the blocks go in.
function heroCard(it,h){
  const k=J([it&&it.id,it&&it.src,it&&it.name]);if(k!==heroKey||!hero){heroKey=k;hero={};const a=it?picOf(it):null,b=it?picOf(it):null;hero.top=b;hero.name=el('b','',it?it.name:W.job||'Working');hero.say=el('small');hero.pc=el('strong');hero.left=el('span');hero.bar=el('i');
    if(a)a.classList.add('dull');hero.e=el('div','now',a?el('div','npic',a,b):null,el('div','ninf',el('div','',hero.name,hero.say),hero.pc),el('div','meter',hero.bar),hero.left)}
  if(hero.top)hero.top.style.clipPath=`inset(${100-h.sh}% 0 0 0)`;hero.pc.textContent=h.sh+'%';hero.bar.style.width=h.sh+'%';if(hero.say.textContent!==h.t)hero.say.textContent=h.t;hero.left.textContent=h.left||'';hero.left.hidden=!h.left;return hero.e}
function builds(){
  if(!W||tabNow!=='builds')return;document.querySelectorAll('#t-builds .faults').forEach(showFault);
  const w=W.world,items=w.items,L=lines(),empty=!items.length&&!L.length,p=W.progress,a=action(),on=W.on,h=howFar();
  const tk=J([a.t,L.map(l=>l.id),on,W.live&&W.live.proof,on||w.paused?p:0,W.part,W.ask,W.wary,W.twin,W.short,W.clash,W.steep,W.undos&&W.undos.length,W.news&&!W.news.later,w.items.map(i=>i.fix),w.todo,W.sunk,W.fresh,W.finished,W.report,S&&[S.joined,S.builder],w.dirty,w.gone,W.owed,empty,w.name]);
  if(tk!==topKey){topKey=tk;const d=[Xt.newsCard()],ask=!on&&decision();
    if(ask)d.push(...ask);
    else if(empty&&!w.gone&&!on){const t=(ic,n,s,f)=>btn('tile',[svg(I[ic]),el('b','',n),el('small','',s)],f);
      d.push(el('p','','Nothing here yet. Add as much as you like, side by side.'),el('div','tiles',t('lib','Ready-made','Homes, castles, land and biomes',()=>{libTab='ready';tab('library')}),t('drop','Download a map','Planet Minecraft and more',()=>tab('get')),t('design','Design with AI','Describe it, and see it take shape',()=>tab('design')),t('pict','A picture in blocks','Turn a photo into a wall or a floor',()=>pickFor('picture'))))}
    else{
      if(on||w.paused&&W.part)d.push(heroCard(items.find(i=>i.status==='part')||(on&&!W.job?items.find(i=>i.status!=='built'):null),h));
      else if(W.finished)d.push(el('div','goodbox',el('b','','Finished'),el('p','',`Everything here is in your world.${p.failed?` The game refused ${esc(p.failed)} ${p.failed===1?'step':'steps'}, listed below.`:''}${W.report?' '+W.report:''}`)));
      else if(S&&S.joined&&w.dirty&&!(W.live&&W.live.proof))d.push(el('p','say',`On the ${cname()}, pause and set ${S.builder} to Operator in the player list.`));
      else if(W.report)d.push(el('p','say',W.report));
      if(!on&&!w.paused)for(const i of items.filter(i=>i.fix))d.push(fixBox(i));
      if(!on&&!w.paused)for(const t of(w.todo||[]).filter(t=>t.do==='out'||t.do==='old'))d.push(el('div','todo',el('span','',el('b','',t.do==='old'?'An old spot is waiting to be cleared':doing(t)),el('small','',spanOf(t.box))),btn('chip','Leave it',()=>leaveIt(t))));
      if(p.failed&&!on)d.push(el('details','',el('summary','',`${esc(p.failed)} ${p.failed===1?'step':'steps'} the game refused${W.finished?', even when tried again':''}`),el('ul','say',(p.samples||[]).map(t=>el('li','',t)))));
      const rest=w.paused&&W.part&&W.part.details,go=goBtn(a);
      d.push(w.paused&&!rest?el('div','gap',go,el('div','two',btn('plain','Stop here',stopSheet),btn('plain','Start again',againSheet))):begun()&&!on&&!empty?el('div','goes',go,rest?btn('plain','Leave them',()=>post('/w/skip')):btn('plain','Start again',againSheet)):go);
      if(W.owed&&!on&&!rest&&!w.dirty)d.push(el('div','two',btn('plain','Try those details again',()=>tidyUp(0)),reportBtn()));
    }
    $('b-top').replaceChildren(...d.filter(Boolean))}
  const lk=J([L.map(l=>[l.id,l.say,l.ask.style]),items.map(i=>[i.id,i.name,i.status,i.src,i.rot,i.w,i.d,i.cut]),w.name,W.worlds.length,on,!!(W.undos||[]).length]);
  if(lk!==listKey){listKey=lk;const d=[];
    if(!empty){const l=[...items].reverse(),want=l.filter(i=>i.status!=='built'),up=l.filter(i=>i.status==='built');
      const row=i=>btn('bld '+i.status,[picOf(i),el('span','',el('b','',i.name),el('small','',`${stat[i.status]}. ${esc(i.w)} by ${esc(i.d)}`)),svg('M9 5l7 7-7 7')],()=>editSheet(i.id));
      const tile=i=>btn('card',[picOf(i),el('b','',i.name),el('small','',`${esc(i.w)} by ${esc(i.d)}, ${esc(i.h)} high`)],()=>editSheet(i.id));
      if(want.length)d.push(el('h2','grp',W.on?'Going up':'Waiting to go up'),...want.map(row));
      if(L.length)d.push(el('h2','grp','Drawn on your map'),el('p','say','These go up one at a time, after your builds.'),...L.map(l=>{const b=btn('bld new',[el('span','lnpic',svg(I[l.ask.kind])),el('span','',el('b','',l.ask.style),el('small','',`Not built yet. ${l.say[0].toUpperCase()+l.say.slice(1)}`)),svg('M9 5l7 7-7 7')],()=>showLine(l.id));b.disabled=on;return b}));
      if(up.length)d.push(el('div','top',el('h2','grp','In your world'),btn('link','Switch world',worldsSheet)),el('div','cards',up.map(tile)));else d.push(el('div','top',el('span'),btn('link','Switch world',worldsSheet)));
      d.push(el('div','two',btn('plain ico',[svg(I.undo),el('span','','Undo last')],()=>Ar.undo()),btn('plain ico',[svg(I.plus),el('span','','Add a build')],()=>{aim=null;if(libTab==='get')libTab='ready';tab('library')})));d.at(-1).firstChild.disabled=W.on||!(W.undos||[]).length}
    $('b-list').replaceChildren(...d)}
}
// editSheet is everything about one build. It redraws itself as things change.
function editSheet(id){
  const it0=W.world.items.find(i=>i.id===id);if(!it0)return;const b=sheet(it0.name,el('div','gap')),body=b.lastChild;let k='';
  const draw=()=>{const it=W.world.items.find(i=>i.id===id);if($('sheet').hidden)return;if(!it){shut();return}const key=J([it,W.on,W.world.items.length]);if(key===k||body.contains(document.activeElement)&&document.activeElement.tagName==='INPUT')return;k=key;b.querySelector('h2').textContent=it.name;
    body.replaceChildren(...(W.on?[el('p','say','Brickie is building. Pause him to change this.')]:card(it)));b.querySelectorAll('.faults').forEach(showFault)};
  editing=id;draw();const i=setInterval(draw,300);onShut=()=>{clearInterval(i);if(editing===id)setTimeout(()=>{if(editing===id&&$('sheet').hidden)editing=0;render()},60)};
}
// fixBox offers to clear the tunnels and rooms of a map that was built before MapDrop dug them out.
const fixBox=it=>el('div','warnbox',el('p','',`${it.name} has open space below ground that got filled in or left out, such as tunnels and cellars.`),btn('','Dig it out',async()=>{if(!(S&&S.joined)){consoleSheet();return}shut();sel=0;await post('/w/dig',{ID:it.id})}));
// crossing gives the builds that share ground with one, and whether it stands wholly inside them.
const crossing=(it,p=it)=>it.terrain||it.loose?[]:W.world.items.filter(o=>o.id!==it.id&&!o.terrain&&!o.loose&&!(it.meet||[]).includes(o.id)&&!(o.meet||[]).includes(it.id)&&o.x<p.x+it.w&&p.x<o.x+o.w&&o.z<p.z+it.d&&p.z<o.z+o.d);
const inside=(it,o,p=it)=>p.x>=o.x&&p.z>=o.z&&p.x+it.w<=o.x+o.w&&p.z+it.d<=o.z+o.d;
const moveClear=it=>post('/w/apart',{ID:it.id,Move:true}).then(r=>{if(!r.error){sel=it.id;mapKey='';render()}});
const stat={new:'Not built yet',part:'Partly built',moved:'Changed since it was built',built:'Built'};
function card(it){
  const set=o=>post('/w/set',{ID:it.id,...o}),over=crossing(it),out=[];
  out.push(el('p','say',`${stat[it.status]}. ${it.w} by ${it.d}, ${it.h} high.`));
  if(it.status==='moved')out.push(el('div','warnbox',el('p','','Your world stays as it is until you tap Change it. If you leave without doing that, this goes back to how it was.'),el('div','two',btn('plain','Put it back',()=>post('/w/keep',{ID:it.id})),btn('go','Change it',()=>{if(S&&S.joined){shut();build()}else{showOnMap(it.id);consoleSheet()}}))));
  if(it.status==='part')out.push(el('div','warnbox',el('p','','Brickie stopped before this was finished.'),el('div','two',btn('plain','Leave as it is',()=>post('/w/keep',{ID:it.id})),btn('go','Finish it',()=>{if(S&&S.joined){shut();build()}else{showOnMap(it.id);consoleSheet()}}))));
  if(over.length&&it.status!=='built'){const on=over.length===1&&inside(it,over[0]),nm=over.map(o=>o.name).join(' and ');out.push(el('div','warnbox',el('p','',on?`It stands on ${nm}. If it would replace anything built there, MapDrop asks you first.`:`It runs into ${nm}. MapDrop asks you before it replaces anything.`),btn('','Move it clear',()=>moveClear(it))));const o=over.find(o=>canMerge(it,o));if(o)out.push(btn('plain ico',[svg(I.merge),el('span','',`Merge it with ${o.name}`)],()=>mergeMaps({a:o.id,b:it.id})))}
  if(it.fix)out.push(fixBox(it));
  if(it.src.down){const s=it.src;if(it.cut>0||s.raise||s.trim)out.push(el('div','gap',el('p','say',s.raise?`Raised so that all ${s.down} layers below its ground fit.`:`Goes ${s.down} layers below ground, and this world has room for ${s.down-it.cut}.`),choose([['Raise it to fit',s.raise,()=>set({Src:{...s,raise:true,trim:false}})],['Leave out the rest',!s.raise,()=>set({Src:{...s,trim:true,raise:false}})]])))}
  else if(it.cut>0)out.push(el('div','warnbox',el('p','',W.world.deep?`Its bottom ${it.cut>1?it.cut+' layers':'layer'} would be far underground, so MapDrop leaves ${it.cut>1?'them':'it'} out.`:`Its bottom ${it.cut} ${it.cut>1?'layers don\'t':'layer doesn\'t'} fit above the bottom of a flat world, so ${it.cut>1?'they\'re':'it\'s'} left out.`),btn('',W.world.deep?'Dig down to keep everything':'Raise it to keep everything',()=>set({Src:{...it.src,full:true}}))));
  else if(it.src.full)out.push(el('div','warnbox',btn('','Sit it level with the ground instead',()=>set({Src:{...it.src,full:false}}))));
  const t=(ic,l,f,c)=>btn(c||'',[svg(I[ic]),el('span','',l)],f);
  out.push(el('div','tools',t('turn','Turn',()=>set({Rot:it.rot+1})),t('cube','3D view',()=>openFull({item:it.id,v:Date.now()},{title:it.name})),t('design','Change',()=>detail({src:it.src,name:it.name,item:it})),t('bin','Remove',()=>{shut();removeIt(it)},'bad')),btn('plain ico',[svg(I.world),el('span','','Show on the map')],()=>showOnMap(it.id)));
  if((entryOf(it)||{}).merge)out.push(el('div','two',btn('plain','Change the join',()=>mergeMaps({of:it.id})),btn('plain','Split them again',()=>sheet('Split '+it.name+'?',el('p','',`Puts the two maps back on your plan as they were before.${it.built?' Your world stays as it is until the next build.':''}`),btn('go','Split them',()=>{shut();sel=0;Mg.split(it.id)}),btn('plain','Keep it as one',shut)))));
  const e=entryOf(it),later=it.status==='built'&&e&&W.library.find(x=>kin(x,e)&&x.added>e.added);if(later)out.push(btn('plain','Update it to the newer version',()=>renew(it,later)));
  if(it.status==='built'&&!it.tidy&&e&&e.has)out.push(btn('plain',`Add its ${e.has}`,()=>tidyUp(it.id)));
  const x=(l,v,f)=>{const i=el('input');i.type='number';i.inputMode='numeric';i.value=v;i.onchange=()=>f(Math.trunc(+i.value||0));return el('label','',l,i)};
  out.push(el('div','xyz xz',x('X',it.x,v=>set({X:v,Z:it.z})),x('Z',it.z,v=>set({X:it.x,Z:v}))));
  const hi=Object.assign(el('input'),{type:'number',value:it.lift}),lift=v=>set({Lift:v});hi.setAttribute('aria-label','Height');hi.onchange=()=>{const v=Math.trunc(+hi.value||0);hi.blur();lift(v)};
  out.push(el('div','step',el('span','','Height'),btn('','−',()=>lift(it.lift-1),'One lower'),hi,btn('','+',()=>lift(it.lift+1),'One higher')),el('p','say',(it.lift?`Sits ${esc(Math.abs(it.lift))} ${Math.abs(it.lift)===1?'block':'blocks'} ${it.lift>0?'above':'below'} the ground${it.fit>0&&it.can?`, and the land slopes ${it.lift>0?'up':'down'} to meet it`:''}.`:'Sits level with the ground.')+(W.world.flat?'':it.at==null?' Brickie measures the ground here before he builds it.':` That's Y ${it.y} here.`)));
  if(!W.world.flat&&it.site&&!it.site.ok&&it.status!=='built'&&(it.site.high-it.site.low>Math.max(12,Math.min(it.w,it.d)/6)||it.site.wet>45))out.push(el('div','warnbox',el('p','',it.site.wet>45?`About ${it.site.wet}% of this spot is under water.`:`The land here goes from Y ${it.site.low} to Y ${it.site.high}, so Brickie would cut into it and slope it to fit. MapDrop asks before it does.`)));
  if(it.can&&!(it.fit>0)&&it.lift)out.push(el('div','warnbox',el('p','',it.lift>0?`Without blending, this stands on a square block of earth ${it.lift} high.`:`Without blending, this sits in a square pit ${-it.lift} deep.`),btn('','Blend it in',()=>set({Fit:true}))));
  if(it.can){const c=Object.assign(el('input'),{type:'checkbox',checked:it.fit>0});c.onchange=()=>set({Fit:c.checked});out.push(el('div','',el('label','tick',c,'Blend it into the land'),el('p','say',it.fit>0?'The ground slopes to meet it, and trees are kept off its walls.':'It keeps a level plot with straight edges, the full size of the build.')))}
  else if(!it.terrain&&!it.loose)out.push(el('p','say',"It's too big to blend into the land, so it keeps straight edges."));
  if(it.src.kind==='lib')out.push(btn('plain','Change its ground level',()=>detail({src:it.src,name:it.name,item:it})));
  out.push(el('details','',el('summary','','More'),btn('plain',it.status==='built'?'Build it again':"It's already in my world",()=>post('/w/built',{ID:it.id,Built:it.status!=='built'})),el('p','say',it.status==='built'?'Rebuilds this one from scratch, for example if it was damaged.':'Marks it as built, so Brickie leaves it alone.'),it.status==='built'?btn('plain','Do its signs, chests, beds and plants',()=>tidyUp(it.id)):null));
  return out;
}
// tidyUp has the builder go round something that's already built, doing its signs, chests, beds and pots.
const tidyUp=id=>{if(!(S&&S.joined)){consoleSheet();return}shut();sel=0;note='';post('/w/details',{ID:id})};
// dropEdits puts a finished build back on the map as it stands, once it's no longer being edited. Coming out of an edit
// without tapping Change it never leaves anything waiting.
let editing=0,dropping=0;
function dropEdits(){if(!W||W.on||W.world.paused||dropping||decision()||S&&S.busy)return;const it=W.world.items.find(i=>i.status==='moved'&&i.id!==sel&&i.id!==editing);if(!it||ghost||W.world.items.some(i=>i.status==='moved'&&(i.id===sel||i.id===editing)))return;dropping=1;post('/w/keep',{ID:it.id}).finally(()=>{dropping=0})}
function removeIt(it){if(!it.built){sel=0;post('/w/remove',{ID:it.id});return}
  const j=S&&S.joined;
  sheet('Remove '+it.name+'?',el('p','',it.read?"Brickie takes it out now and puts back what was there before. If anything else has been built there since, he asks first. You can undo it, except for what's inside chests.":W.world.flat?'Brickie takes it out now, then puts back the ground your world started with. If anything else has been built there since, he asks first. You can undo it, except for what\'s inside chests.':"Brickie clears the space it stands in now. He can't bring back the natural ground that was there before it was built."),btn('go',j?'Take it out now':'Join your world first',async()=>{shut();if(!j){consoleSheet();return}sel=0;const r=await post('/w/remove',{ID:it.id});if(!r.error)build(false,false,true)}),btn('plain','Leave it in the world, but take it off this map',()=>{shut();sel=0;post('/w/keep',{ID:it.id,Forget:true})}),btn('plain','Keep it',shut))}

// ---- choosing a console and joining
function consoleSheet(){
  const b=sheet('Your console',el('div','gap')),body=b.lastChild;let k='';
  const draw=()=>{if($('sheet').hidden||!W||!S)return;const n=cname(),key=J([W.console,S.hosts,S.joined,S.finding,S.busy,S.account,S.host,W.on]);if(key===k)return;k=key;body.textContent='';
    const pk=el('div','pick',[['xbox','Xbox'],['ps5','PS5'],['switch','Switch']].map(([id,t])=>{const x=btn('',t,async()=>{await post('/w/conf',{Console:id});if(S&&!S.finding&&!S.joined)find();draw()});x.setAttribute('aria-pressed',String(W.console===id));return x}));if(!W.console&&!S.joined){body.append(el('p','','Which one do you play Minecraft on?'),pk);return}body.append(pk);
    if(S.joined){body.append(el('div','host',el('span','big','In '+S.host.world),el('small','',`Set ${S.builder} to Operator in the player list, every time Brickie joins.`)),btn('plain','Leave the world',()=>fetch('/leave',{method:'POST',headers:hd}).then(poll)))}
    else{
      body.append(el('ol','',[`On the ${n}, open any world with cheats on. Creative is best while Brickie builds.`,'In its Multiplayer settings, turn on Visible to LAN players.',`Leave it open, with this phone on the same Wi-Fi.`].map(t=>el('li','',t))));
      if(W.console!=='xbox')body.append(el('p','say',W.console==='ps5'?"PS5 support is new and hasn't been tried on a real PS5 yet. Minecraft may ask for PS Plus or a linked Microsoft account before it lets you turn on multiplayer.":"Switch support is new and hasn't been tried on a real Switch yet. Minecraft may ask for Nintendo Switch Online or a linked Microsoft account before it lets you turn on multiplayer."));
      if(!S.finding)body.append(btn('go',`Find my ${n}`,find));
      else if(!S.hosts.length)body.append(el('p','say','Looking for open worlds on this Wi-Fi. If nothing shows after 20 seconds, check the steps above and close Minecraft on this phone.'));
      else for(const h of S.hosts)if(h.newer)body.append(Xt.behind(h));else{const x=btn('host',[el('span','big',S.busy||'Join '+(h.world||'Unnamed world')),el('small','',h.problem||`Hosted by ${h.owner}, version ${h.version}. ${h.guest?'Takes guests, so no account needed.':'Needs a signed-in account. Sign Brickie in first, below.'}`)],()=>joinW(h.id));x.disabled=!!S.busy;body.append(x)}
    }
    if(!S.joined)body.append(btn('link',"If it won't take guests, sign Brickie in",accountSheet));
    b.querySelectorAll('.faults').forEach(showFault)};
  draw();const i=setInterval(draw,400);onShut=()=>clearInterval(i);if(W&&W.console&&S&&!S.finding&&!S.joined)find();
}
document.querySelectorAll('.cons').forEach(c=>{c.onclick=consoleSheet});
$('wname').onclick=()=>worldsSheet();
function optionsSheet(){
  const t=(l,on,k,d)=>{const x=el('label','tick',Object.assign(el('input'),{type:'checkbox',checked:on}),l);x.firstChild.onchange=e=>post('/w/conf',{[k]:e.target.checked});return el('div','',x,el('p','say',d))};
  sheet('Options',t('Finish the details',W.details,'Details',"Signs, chests, bed colours and potted plants. Once the blocks are in, Brickie goes round and does these by hand. If the console won't have it, the build still counts as finished."),t('Build gently',W.gentle,'Gentle','Slower, for a console that struggles while Brickie builds.'),t('Tell me about new versions',!W.noNews,'News','Looks at the MapDrop page on GitHub when you open the app. Nothing about you or your phone is sent.'),btn('go','Done',shut));
}
// accountSheet signs Brickie in, for worlds that don't take guests.
function accountSheet(){
  const b=sheet('Sign Brickie in',el('div','gap')),body=b.lastChild;let k='';
  const send=p=>fetch(p,{method:'POST',headers:hd}).then(()=>{k=''});
  const draw=()=>{if($('sheet').hidden||!S||!S.account)return;const a=S.account,key=J(a);if(key===k)return;k=key;
    body.replaceChildren(...[el('p','',a.signedIn?'Brickie is signed in.':"Most worlds take guests, so you only need this if yours won't."),el('p','say',"Use a second Microsoft account, never the one you play on. You type the password on Microsoft's own page."),
      a.code?el('p','',"Open Microsoft's page and enter this code:"):null,a.code?el('p','big code',a.code):null,a.code?btn('plain','Open the page',()=>A&&A.open?A.open(a.url):open(a.url,'_blank','noopener')):null,
      a.error?el('div','warnbox',el('p','',a.error)):null,btn(a.signedIn||a.code?'plain':'go',a.signedIn?'Sign out':a.code?'Get a new code':'Get a sign-in code',()=>send(a.signedIn?'/signout':'/signin'))].filter(Boolean))};
  draw();const i=setInterval(draw,400);onShut=()=>clearInterval(i);
}
function helpSheet(){
  const n=cname(),p=(h,...l)=>[el('h2','grp',h),el('ol','',l.map(t=>el('li','',t)))];
  sheet('How to use MapDrop',...p('Join your world',`On the ${n}, open a world with cheats on, and turn on Visible to LAN players. Flat and ordinary worlds both work.`,`On the Live Map, tap Find my ${n} and join. Your phone needs the same Wi-Fi.`,`On the ${n}, pause and set Brickie to Operator. He needs this every time he joins.`),
    ...p('Build something','Tap Bring Brickie to me, and the land round you appears on the Live Map.','Tap a spot, then Build here, and choose from the Library.','Drag it to move it, then tap Build it. Undo, on the right of the map, takes it back.'),
    ...p('Maps that go underground','MapDrop digs out tunnels and cellars for you. Open the map in the Library to see it from the side.','If the yellow line isn\'t where the ground should be, drag it.','A Classic Flat world only has room for 2 layers. For deep maps, make a flat world with the Overworld preset.'),
    ...p('Merge two maps','Drag one until the two overlap, by about 40 blocks if you can. Pick one of them, then tap Merge them.','Drag the yellow line to choose where one gives way to the other. Look at it in 3D before you keep it.','To change it later, or take the two apart, open it under Edit.'),
    ...p('Work on an area','On the Live Map, tap the dotted square. Drag the box and its corners over what you want.','Save keeps a copy you can put back. Copy puts it in your Library. Level, Fill, Swap, Trees and Clear change it, and Undo takes that back.'),
    ...p('Players','Open Players to see everyone in your world: how they look, what they\'re wearing, and what they\'re carrying.','Tap someone to give them things, enchant what they\'re holding, teleport them and more.','World, at the top, has the time, weather, rules and mobs, and any command you like.'),
    ...p('Get about','Tap a tile, then Send Brickie or Bring me.','See in 3D works the same way: tap any block.'),btn('go','Got it',shut));
}
let moreKey='';
function more(){
  if(!W)return;document.querySelectorAll('#t-more .faults').forEach(showFault);const j=S&&S.joined,a=S&&S.account||{},w=W.world,n=w.items.length,k=J([j,S&&S.host,W.console,w.name,n,W.worlds.length,a.signedIn,W.details,W.gentle,W.noNews,W.news,W.backed,W.saves.length,W.undos.length,cat&&cat.version]);if(k===moreKey)return;moreKey=k;
  const r=(ic,t,d,f,c)=>{const b=btn('bld menu',[svg(I[ic]),el('span','',el('b','',t),el('small','',d)),svg('M9 5l7 7-7 7')],f);b.style.setProperty('--i',c);return b},days=W.backed?Math.floor((Date.now()/1000-W.backed)/86400):-1;
  $('more').replaceChildren(...[Xt.newsCard(),el('h2','grp','Your world'),el('div','gap',
    r('link',`Your ${cname()}`,j?`Joined "${S.host.world}"`:'Not joined. Choose your console and join your world.',consoleSheet,'#7fdc6a'),
    r('plans','Your worlds',`${w.name} is open, with ${n===1?'1 build':n+' builds'}.`,worldsSheet,'#6cc4ff'),
    r('keep','Saved areas',W.saves.length?`${W.saves.length===1?'1 copy':W.saves.length+' copies'} of parts of your world${W.undos.length?', and recent changes to undo':''}.`:'Keep a copy of part of your world, and put it back later.',()=>Ar.saved(),'#ffb36b')),
    el('h2','grp','MapDrop'),el('div','gap',
    r('backup','Backup',days<0?"Keep everything in one file. You haven't made one yet.":days<1?'Made today.':`Last made ${days===1?'yesterday':days+' days ago'}.`,Xt.backupSheet,'#ffc94d'),
    r('gear','Options',`${W.details?'Finishes signs, chests and beds':'Leaves signs, chests and beds'}. ${W.gentle?'Builds gently.':'Builds at full speed.'}`,optionsSheet,'#c79bff'),
    r('news','Check for updates',W.news?'MapDrop update available!':`You have MapDrop ${cat?cat.version:''}.`,Xt.updates,'#6cc4ff'),
    r('user','Sign Brickie in',a.signedIn?'Signed in.':"Only if your world won't take guests.",accountSheet,'#8fe3e0')),
    el('h2','grp','Help'),el('div','gap',r('help','How to use MapDrop','Joining, building and getting about.',helpSheet,'#ff8fb8'),
    r('world','Welcome screens','What you see the first time you open MapDrop.',()=>intro.open(W.console),'#a8ea6a'),
    r('report','Copy a report','If something goes wrong, send this with your message.',async()=>{copy(await fetch('/report',{headers:hd}).then(r=>r.text()));sheet('Report copied',el('p','','Paste it where you want to send it. It lists what MapDrop did when it joined your world, what it read, and why Brickie left if he was dropped, including the addresses of your phone and console on your home Wi-Fi.'),btn('go','Done',shut))},'#ff8f78')),
    el('p','say',`MapDrop ${cat?cat.version:''}${S&&S.plays?`, for Minecraft ${S.plays}`:''}. Not an official Minecraft product. Not approved by or associated with Mojang or Microsoft.`)].filter(Boolean));
}
function worldsSheet(){
  const w=W.world,nm=Object.assign(el('input','field'),{value:w.name}),gr=Object.assign(el('input','field'),{type:'number',value:w.ground}),fl={checked:w.flat},kind=choose([['Flat',w.flat,()=>flip(true)],['Normal, with hills',!w.flat,()=>flip(false)]]),flip=v=>{fl.checked=v;[...kind.children].forEach((c,i)=>c.setAttribute('aria-pressed',String(i===(v?0:1))));fsay.textContent=v?'MapDrop measures this itself before it first builds.':'MapDrop finds the ground at each spot by itself, and slopes the land to meet what you build.';grl.hidden=!v},fsay=el('p','say'),grl=el('label','f','Ground height',gr);flip(w.flat);
  sheet('Your worlds',el('p','say','MapDrop keeps a separate list of builds for each Minecraft world. Pick the one you have open.'),W.worlds.map(x=>{const b=btn('host',[el('span','big',x.name),el('small','',x.items===1?'1 build':x.items+' builds')],async()=>{shut();sel=0;await post('/w/world',{Do:'open',ID:x.id});render()});b.setAttribute('aria-pressed',String(x.id===w.id));return b}),
    el('div',begun()&&!W.on?'two':'',begun()&&!W.on?btn('plain','Start this one again',againSheet):null,btn('plain','Add a world',async()=>{shut();sel=0;await post('/w/world',{Do:'new',Name:'World '+(W.worlds.length+1)});render()})),
    el('details','',el('summary','','Settings for '+w.name),el('label','f','Name',nm),el('p','say','What kind of world is it?'),kind,grl,fsay,
      btn('plain','Save',async()=>{await post('/w/world',{Do:'set',Name:nm.value,Flat:fl.checked,...(fl.checked?{Ground:Math.trunc(+gr.value)}:{})});if(!note)shut();render()}),
      w.items.length?btn('plain','Save all these builds as a world file',()=>exportIt({What:'world'})):null,
      w.items.length&&lines().length?el('p','say',"That file doesn't include what you've drawn, only your builds."):null,
      btn('plain bad','Delete it from MapDrop',()=>{const x=sheet('Delete '+w.name+'?',el('p','','Your Minecraft world stays exactly as it is. MapDrop only forgets what it built there, so it can\'t move, remove or undo those builds.'),btn('go','Delete it',async()=>{shut();sel=0;await post('/w/world',{Do:'delete',ID:w.id});render()}),btn('plain','Keep it',shut))})));
}

// ---- library
let libTab='ready';
const libC=(img,name,sub,f,m)=>{const i=el('img',m?'map':'');i.loading='lazy';i.alt='';i.src=img;return btn('card',[i,el('b','',name),el('small','',sub)],f)};
const presetCard=p=>libC('/thumb/'+p.id+'.webp?t='+T,p.name,p.about,()=>detail({src:{kind:'preset',id:p.id,size:Math.min(1,p.sizes.length-1),style:p.styles[0],v:p.v},name:p.name}));
const landCard=(x,w)=>libC('/thumb/b-'+x.id+'.webp?t='+T,x.name,x.about||'',()=>detail({src:{kind:'biome',id:x.id,w,d:w,hills:1,seed:1},name:x.name}));
const libCard=e=>libC('/w/top.png?'+q({t:T,src:J({kind:'lib',id:e.id}),pic:1}),e.name,`${e.from==='Picture'?'Picture':e.kind==='design'?'Your design':e.from==='Copied'?'Copied from a world':/structure/i.test(e.from||'')?'Structure':e.from==='Schematic'?'Schematic':(e.from||'')+' map'}, ${e.w} by ${e.d}`,()=>detail({src:{kind:'lib',id:e.id},name:e.name,entry:e}),1);
function library(){
  if(!cat||!W)return;const an=$('aimnote');an.hidden=!aim;if(aim)an.textContent=`Pick something to build at X ${aim.x}, Z ${aim.z}.`;const b=$('libs');[...$('libseg').children].forEach(x=>x.setAttribute('aria-pressed',String(x.dataset.k===libTab)));
  const find=$('libq').value.trim().toLowerCase(),k=J([libTab,find,W.library]);$('libseg').hidden=!!find;document.querySelectorAll('#t-library .faults').forEach(showFault);$('libbusy').hidden=!(S&&S.busy);$('libbusy').textContent=S?S.busy:'';if(b.dataset.k===k)return;b.dataset.k=k;b.textContent='';
  if(find){const words=find.split(/\s+/),hit=(...t)=>{const s=t.join(' ').toLowerCase();return words.every(w=>s.includes(w))},row=(t,l)=>{if(!l.length)return;const box=el('div','cards',l);b.append(el('h2','grp',t),box)};
    row('My maps',(W.library||[]).filter(e=>hit(e.name,e.from||'')).map(libCard));
    row('Ready-made',cat.presets.filter(p=>hit(p.name,p.about,p.group,...p.styles)).map(presetCard));
    row('Land',cat.biomes.filter(x=>hit(x.name,x.about||'','biome land')).map(x=>landCard(x,x.about?512:96)));
    if(!b.children.length)b.append(el('p','',`Nothing matches "${$('libq').value.trim()}".`),el('div','two',btn('plain','Find a map to download',()=>{$('libq').value='';tab('get')}),btn('plain','Design it with AI',()=>{$('ask').value=$('libq').value;$('libq').value='';tab('design')})))}
  else if(libTab==='ready'){const g=[...new Set(cat.presets.map(p=>p.group))],first=['Furnished houses and shops','Grand buildings','Garden and street'];g.sort((x,y)=>(first.indexOf(x)+1||9)-(first.indexOf(y)+1||9));const jump=el('div','seg jump');b.append(jump);for(const n of g){const h=el('h2','grp',n),box=el('div','cards');jump.append(btn('',{'Furnished houses and shops':'Houses and shops','Grand buildings':'Grand','Garden and street':'Garden'}[n]||n,()=>h.scrollIntoView({block:'start',behavior:matchMedia('(prefers-reduced-motion:reduce)').matches?'auto':'smooth'})));b.append(h,box);for(const p of cat.presets)if(p.group===n)box.append(presetCard(p))}}
  else if(libTab==='biomes'){b.append(el('p','say',"Lay one of these down first, then put buildings on top. The game's own biome doesn't change, so grass colour and weather stay as they are."));
    const land=x=>x.about,row=(t,say,l,w)=>{const box=el('div','cards');for(const x of l)box.append(landCard(x,w));b.append(el('h2','grp',t),el('p','say',say),box)};
    row('Natural landscapes','Large pieces of country, shaped by rivers and weather, up to 2,048 by 2,048.',cat.biomes.filter(land),512);row('Simple biomes','Hills, water, trees and plants in the look of each biome, up to 1,024 by 1,024.',cat.biomes.filter(x=>!land(x)),96)}
  else if(libTab==='get'){const t=(ic,n,s,f,c)=>{const x=btn('tile',[svg(I[ic]),el('b','',n),el('small','',s)],f);x.style.setProperty('--i',c);return x};
    b.append(el('div','tiles wide',t('design','Design with AI','Describe it, and watch it take shape',()=>tab('design'),'#c79bff'),t('pict','A picture in blocks','A photo as a wall or a floor',()=>pickFor('picture'),'#ff8fb8'),t('file','Open a file','A map or structure on your phone',()=>pickFor('library'),'#6cc4ff'),t('area','Copy from your world','Drag a box on the Live Map',()=>{tab('world');if(lit())$('areab').click();else fault('Join your world first, then tap Area on the Live Map.')},'#7fdc6a')),el('h2','grp','Maps to download'));sites(b)}
  else{b.append(el('div','two',btn('plain','Open a file',()=>pickFor('library')),btn('plain','Get more maps',()=>tab('get'))),el('p','say','Opens .mcworld, Java .zip, .mcstructure, .schem, .litematic and .schematic files.'));
    if(!W.library||!W.library.length)b.append(el('p','','Nothing here yet. Maps you open, areas you copy and designs you save are kept here.'));
    else{const box=el('div','cards');for(const e of W.library)box.append(libCard(e));b.append(box)}}
}
$('openf').onclick=()=>pickFor('library');$('libq').oninput=()=>{library();$('libs').parentNode.scrollTop=0};
for(const x of $('libseg').children)x.onclick=()=>{libTab=x.dataset.k;library();$('libs').parentNode.scrollTop=0};
function pickFor(w){wantFor=w;pick()}
window.took=async(name,f)=>{ // a file chosen in a browser, for testing off the phone
  const w=wantFor;wantFor='';if(w==='picture'){Xt.picture(f);return}
  if(w==='backup'){await fetch('/w/incoming',{method:'POST',headers:hd,body:f});if(!await Xt.isBackup())fault("That file isn't a MapDrop backup.");return}
  shut();tab('library');libTab='mine';library();const r=await post('/w/import?name='+encodeURIComponent(name),f,true);if(!r.error)waitImport()};
window.opened=async name=>{ // a file chosen here, or shared from another app
  const w=wantFor;wantFor='';if(w==='picture'){Xt.picture(await fetch('/w/incoming',{headers:hd}).then(r=>r.blob()));return}
  if(await Xt.isBackup())return;if(w==='backup'){fault("That file isn't a MapDrop backup.");return}
  if(/\.(jpe?g|png|webp|gif)$/i.test(name)){Xt.picture(await fetch('/w/incoming',{headers:hd}).then(r=>r.blob()));return}
  shut();tab('library');libTab='mine';library();const r=await post('/w/import?saved=1&name='+encodeURIComponent(name));if(!r.error)waitImport()};
window.saved=n=>{sheet('Saved',el('p','',/\.mapdrop$/i.test(n||'')?'Your backup is saved. Keep a copy somewhere off this phone, such as Google Drive.':'Open the file on a phone or PC with Minecraft and it adds itself as a world. MapDrop can open it too.'),btn('go','Done',shut));poll()};
window.problem=m=>{wantFor='';fault(m)};
async function waitImport(){const was=W.last;for(let i=0;i<12000;i++){await new Promise(r=>setTimeout(r,300));await poll();try{const s=await fetch("/state",{headers:hd}).then(r=>r.json());if(!s.busy)break}catch(e){}}if(W.last&&W.last!==was){const e=W.library.find(e=>e.id===W.last);if(e)detail({src:{kind:'lib',id:e.id},name:e.name,entry:e})}}

// ---- one thing in detail, before it goes on the map
function detail(o){
  let src={...o.src},v,timer,gv,gt,unset=0;const clean=()=>{const {w0,d0,...x}=src;return J(x)},final=()=>{const x=JSON.parse(clean());if(unset){delete x.line;delete x.down}return x};const it=o.item,p=src.kind==='preset'?cat.presets.find(x=>x.id===src.id):null,e=src.kind==='lib'?W.library.find(x=>x.id===src.id):null;
  const bio=src.kind==='biome'?cat.biomes.find(x=>x.id===src.id):null,most=bio?bio.max:0;
  const box=el('div','view'),opts=el('div',''),say=el('p','say',p?p.about+'.':bio&&bio.about?bio.about+'.':src.kind==='biome'?'Slopes to flat ground at its edges.':e?`${e.w} by ${e.d}, ${e.h} high. `+(e.area?`This part is round X ${e.area.CX}, Z ${e.area.CZ} of the original.`:e.from==='Copied'?'Copied from your world.':e.kind==='map'?'The whole map.':'')+(e.has?` Has ${e.has}${W.details?', which Brickie does as he builds':''}.`:''):''),est=el('p','say');
  let asked='';const guess=async()=>{const k=clean()+W.console+W.gentle;if(k===asked)return;asked=k;est.textContent='Working out how long it takes';try{const r=await fetch('/w/estimate?'+q({src:clean()}),{headers:hd}),x=r.ok?await r.json():null;if(k===asked)est.textContent=x?`Takes ${x.secs<50?'less than a minute':'about '+dur(x.secs)} to build${x.steps>=1000?` (${x.rough?'roughly ':''}${esc(x.steps<1e4?x.steps:Math.round(x.steps/1000)*1000)} steps)`:''}.`:''}catch(e){if(k===asked)est.textContent=''}};let wait;
  const show=()=>{clearTimeout(timer);clearTimeout(wait);timer=setTimeout(()=>v.show({src:clean()}),src.kind==='biome'?180:0);wait=setTimeout(guess,src.kind==='biome'?700:60)};
  const seg=(l,cur,f)=>{const s=el('div','seg');l.forEach((t,i)=>{const b=btn('',t,()=>{f(i,t);[...s.children].forEach((c,k)=>c.setAttribute('aria-pressed',String(k===i)));show()});b.setAttribute('aria-pressed',String(cur===i));s.append(b)});return s};
  const range=(l,min,max,step,val,f)=>{const i=Object.assign(el('input'),{type:'range',min,max,step,value:val}),t=el('span','',l(val));i.oninput=()=>{t.textContent=l(+i.value);f(+i.value);show()};const o=el('label','f',t,i);o.put=x=>{i.value=x;t.textContent=l(x)};return o};
  const tick=(t,on,f)=>{const i=Object.assign(el('input'),{type:'checkbox',checked:on});i.onchange=()=>f(i.checked);return el('label','tick',i,t)};
  if(p){if(p.sizes.length>1)opts.append(seg(p.sizes,src.size||0,i=>src.size=i));if(it&&(p.v||0)>(src.v||0)){const n=el('div','',el('p','say','This uses an older design. The new one has more room to move about.'),btn('plain','Switch to the new design',()=>{src.v=p.v;n.remove();show()}));opts.append(n)}if(p.styles.length>1)opts.append(seg(p.styles,Math.max(0,p.styles.indexOf(src.style)),(i,t)=>src.style=t))}
  if(src.kind==='biome'){
    const list=most>1024?[256,512,1024,2048]:[64,128,256,512],mark=()=>[...sizes.children].forEach((c,k)=>c.setAttribute('aria-pressed',String(src.w===list[k]&&src.d===list[k])));
    const rw=range(x=>esc(x)+' blocks east to west',16,most,16,src.w,x=>{src.w=x;mark()}),rd=range(x=>esc(x)+' blocks north to south',16,most,16,src.d,x=>{src.d=x;mark()});
    const sizes=seg(list.map(x=>esc(x)),-1,i=>{src.w=src.d=list[i];rw.put(src.w);rd.put(src.d)});mark();
    opts.append(el('p','say','How many blocks across:'),sizes,rw,rd,range(x=>x<.3?'Almost flat':x<.8?'Gentle hills':x<1.4?'Natural hills':'Tall hills',.1,2.5,.1,src.hills||1,x=>src.hills=x),tick('Leave out grass and flowers, which is quicker to build',!!src.bare,x=>{if(x)src.bare=true;else delete src.bare;show()}),btn('plain','Try a different shape',()=>{src.seed=(src.seed||1)+1;show()}))}
  if(e){
    if(e.kind==='map'){box.style.height='min(34vh,300px)';if(!src.down){src.line=(it?it.base:e.ground)+1;src.down=2;unset=1}}
    if(e.kind==='design'&&e.from!=='Picture')opts.append(btn('plain','Change it with AI',async()=>{const r=await post('/w/ai/open',{ID:e.id});if(!r.error){shut();tab('design')}}));
    if(e.kind==='map'){src.w0=e.w;src.d0=e.d;const line=(src.line||(it?it.base+1:e.ground+1))-1,note=el('div','gap');
      const room=()=>{const n=src.down||2,r=W.world.room,most=W.world.flat&&n>r;note.replaceChildren(...(!most?[]:[el('p','say',`${W.world.deep?'Your world has':'A Classic Flat world only has'} room for ${r} layers below the ground, and this map needs ${n}. Nothing is lost if you raise it.`),choose([['Raise it to fit',src.raise,()=>{src.raise=true;delete src.trim;room();show()}],['Leave out the rest',src.trim,()=>{src.trim=true;delete src.raise;room();show()}]]),el('p','say',src.raise||src.trim?'':'Or pick when you build. A new flat world with the Overworld preset has room for about 62.')]))};
      gv=Ground({el,btn,q,hd,T}).view(src,{line,down:unset?0:src.down,world:W.world,note,change:(o,first)=>{unset=0;const was=src.line;src.line=o.line;src.down=o.down;room();if(first&&(was===o.line||!was&&line===o.line-1))return;v.show({src:clean()},true);clearTimeout(gt);if(!it)gt=setTimeout(()=>post('/w/lib',{Do:'ground',ID:e.id,Ground:o.line-1}).then(()=>tops.clear()),500)}});
      opts.append(gv.node)}
    const more=el('details','',el('summary','','More'));
    if(e.id===W.last&&e.kind==='map'&&e.area)opts.append(el('p','say','How much of the original map to take, round the same spot:'),seg(['256','512','1,024','Everything'],[256,512,1024].indexOf(e.area.Radius*32),async i=>{shut();const r=await post('/w/reimport',{X:i<3?e.area.CX:0,Z:i<3?e.area.CZ:0,Size:[256,512,1024,0][i]});if(!r.error)waitImport()}));
    if(e.id===W.last&&e.kind==='map'){const x=Object.assign(el('input'),{type:'number',value:e.area?e.area.CX:0}),z=Object.assign(el('input'),{type:'number',value:e.area?e.area.CZ:0}),s=el('select','field',[['128','128 blocks'],['256','256 blocks'],['512','512 blocks'],['1024','1,024 blocks'],['0','Everything']].map(([a,b])=>Object.assign(el('option','',b),{value:a})));s.value=e.area&&e.area.Radius<=32?String(e.area.Radius*32):'0';
      more.append(el('p','say','Take a different part of the original map. Everything means up to 2,048 by 2,048, round where players start.'),el('div','xyz',el('label','','Centre X',x),el('label','','Centre Z',z),el('label','','Size',s)),btn('plain','Read that part',async()=>{shut();const r=await post('/w/reimport',{X:+x.value,Z:+z.value,Size:+s.value});if(!r.error)waitImport()}))}
    const nm=Object.assign(el('input','field'),{value:e.name});nm.onchange=()=>post('/w/lib',{Do:'rename',ID:e.id,Name:nm.value});
    more.append(el('label','f','Name',nm),btn('plain bad','Delete from library',async()=>{const r=await post('/w/lib',{Do:'delete',ID:e.id});if(!r.error)shut()}));opts.append(more);
  }
  [...opts.children].forEach((c,i)=>{if(i)c.style.marginTop='10px'});
  const go=btn('go',it?(it.built?'Use this':'Update it'):aim?`Place it at X ${aim.x}, Z ${aim.z}`:'Place it on the map',async()=>{go.disabled=true;const x=final(),r=it?await post('/w/set',{ID:it.id,Src:x}):await addIt(x,o.name);go.disabled=false;if(r.error)return;shut();sel=it?it.id:r.added;tab('world');sel=it?it.id:r.added;focusOn(sel)});
  const f=btn('plain','Save as a world file',()=>exportIt({What:'item',Src:final()},f));
  const top=btn('fab grow',svg(I.grow),()=>{const a=v.args;shut();openFull(a||{src:clean()},{title:o.name})},'Look closer: full screen, layers and materials');box.append(top);const old=it||!e||aim?[]:W.world.items.filter(i=>i.built&&kin(entryOf(i),e)),up=old.length&&old[0];
  if(up)go.className='plain',go.textContent='Place another copy';
  sheet(o.name,box,say,...(up?[el('div','warnbox',el('p','',`An earlier version of ${e.name} is already built in your world. This one can take its place, on the same spot and at the same height.`),btn('go','Update the one in my world',()=>renew(up,e)))]:[]),est,opts,f,el('div','foot',go));v=view3d(box);if(it)editing=it.id;onShut=()=>{clearTimeout(timer);clearTimeout(wait);asked='';v.free();if(gv)gv.free();if(it)setTimeout(()=>{if(editing===it.id&&$('sheet').hidden)editing=0;render()},60)};show();
}
// kin says whether two library maps are versions of one map: the same name and the same size.
const same=n=>String(n).toLowerCase().replace(/[\s_]*\(\d+\)$/,'').trim();
const kin=(a,b)=>a&&b&&a.id!==b.id&&a.kind==='map'&&b.kind==='map'&&a.w===b.w&&a.d===b.d&&same(a.name)===same(b.name);
const entryOf=it=>it.src.kind==='lib'?W.library.find(x=>x.id===it.src.id):null;
// renew puts another version of a map where one is already built. Brickie builds it once the player taps Change it.
async function renew(it,e){const {id,...src}=it.src,r=await post('/w/set',{ID:it.id,Src:{...src,id:e.id}});if(r.error)return;shut();sel=it.id;tab('world');sel=it.id;focusOn(it.id);editSheet(it.id)}
const addIt=(src,name)=>{const c=aim||(W.world.items.length||lit()?cam:{x:0,z:0});return post('/w/add',{Src:src,Name:name,CX:Math.round(c.x),CZ:Math.round(c.z),Rot:0})};
function focusOn(id){const i=W.world.items.find(i=>i.id===id);if(!i||!cv.clientWidth)return;const [x0,z0]=toW(0,0),[x1,z1]=toW(cv.clientWidth,cv.clientHeight);if(i.x<x0||i.z<z0||i.x+i.w>x1||i.z+i.d>z1||W.world.items.length===1)fit();render();paintMap()}
async function exportIt(o,b){
  const t=b&&b.textContent;if(b){b.disabled=true;b.textContent='Making the file'}
  const r=await fetch('/w/export',{method:'POST',headers:hd,body:J(o)}).then(r=>r.json()).catch(()=>({error:"The file couldn't be made."}));if(b){b.disabled=false;b.textContent=t}
  if(r.error){fault(r.error);return}if(A&&A.save)A.save(r.name,r.file);else{const a=el('a');a.href='/w/file?'+q({t:T,name:r.file});a.download=r.name;a.click()}
}

// ---- places to download maps from
const SITES=[
  {n:'Planet Minecraft',i:'P',c:['#5d8a3a','#8fc05a'],d:'The biggest choice: castles, cities, ships and whole worlds from other players.',l:[['Java worlds','https://www.planetminecraft.com/projects/?platform=1&share=world_link'],['Bedrock worlds','https://www.planetminecraft.com/projects/?platform=2&share=world_link'],['Schematics','https://www.planetminecraft.com/projects/?share=schematic']]},
  {n:'MinecraftMaps',i:'M',c:['#8a5a34','#c08a4e'],d:'Maps made for playing: adventure, survival, puzzles and big builds.',l:[['Builds','https://www.minecraftmaps.com/creation'],['Adventure','https://www.minecraftmaps.com/adventure'],['Survival','https://www.minecraftmaps.com/survival'],['Bedrock','https://www.minecraftmaps.com/bedrock']]},
  {n:'CurseForge',i:'C',c:['#a8482c','#e0764f'],d:'Worlds and Bedrock maps, with counts of how often each one is downloaded.',l:[['Java worlds','https://www.curseforge.com/minecraft/worlds'],['Bedrock maps','https://www.curseforge.com/minecraft-bedrock/maps']]},
  {n:'MCPEDL',i:'E',c:['#3a6a8c','#64a3c9'],d:'Bedrock only, so most files here need no converting.',l:[['Bedrock maps','https://mcpedl.com/maps/']]}];
const browse=u=>{if(A&&A.browse)A.browse(u);else open(u,'_blank','noopener')};
function sites(b){
  b.append(el('p','','Find a map you like and tap its download button. MapDrop catches the file and puts it in your library.'));
  for(const s of SITES){const i=el('i','',s.i);i.style.setProperty('--c1',s.c[0]);i.style.setProperty('--c2',s.c[1]);b.append(el('div','site',i,el('b','',s.n),el('p','',s.d),el('div','',s.l.map(([t,u])=>btn('plain',t,()=>browse(u),t+' on '+s.n)))))}
  const u=Object.assign(el('input','field'),{placeholder:'Paste a link to any other site',inputMode:'url',autocapitalize:'off',spellcheck:false}),go=()=>{let v=u.value.trim();if(!v)return;if(!/^https?:/i.test(v))v='https://'+v;v=v.replace(/^http:/i,'https:');try{if(!new URL(v).hostname.includes('.'))throw 0}catch(e){fault("That doesn't look like a web address.");return}browse(v)};u.onkeydown=e=>{if(e.key==='Enter')go()};u.setAttribute('aria-label','Link to another site');
  b.append(el('div','goes',u,btn('plain','Open',go)),el('h2','grp','Which file to pick'),el('ul','say',['If a page offers both, Bedrock maps keep more of their detail than Java ones.','World saves (.mcworld, .zip) and structures (.mcstructure, .schem, .litematic, .schematic) all work.','Mods, texture packs and .rar files don\'t.','Maps that rely on command blocks or custom add-ons come across as buildings only.'].map(t=>el('li','',t))),el('p','say','These sites aren\'t run by MapDrop, and they show adverts. If a page asks you to install something, close it. Maps belong to the people who made them, so check the page before you share one.'));
}
window.downloaded=name=>{wantFor='library';window.opened(name)};

// ---- design with AI
let dv=null,dver='',ideas=['A wizard\'s tower on a rocky hill, with a crooked roof and a glowing library inside','A fishing village on a small bay, with a pier, a tavern and five cottages','A Japanese garden with a tea house, a koi pond and cherry trees','A ruined temple in a jungle, half swallowed by vines','A cosy medieval tavern with a stable and a beer garden'];
function design(){
  if(!W)return;const a=W.ai,d=a.draft,on=a.on,sv=a.services.find(s=>s.id===a.provider);document.querySelectorAll('#t-design .faults').forEach(showFault);
  $('aiset').lastChild.textContent=sv&&(a.keys[a.provider]||sv.id==='other')?sv.name:'Set up AI';$('aiset').className='chip'+(sv&&(a.keys[a.provider]||sv.id==='other')&&a.model?' on':'');
  const ready=!!(sv&&a.model&&(a.keys[a.provider]||sv.id==='other'));
  $('d-new').hidden=!!d||on;$('d-out').hidden=!d&&!on;$('d-run').hidden=!on;$('d-done').hidden=on||!d;
  const g=$('d-go');g.textContent=ready?'Design it':'Set up an AI to design it';g.onclick=ready?()=>start($('ask').value,false):aiSheet;
  if(on){const m=Math.floor(a.secs/60),s=a.secs%60;$('d-stat').firstChild.textContent=a.parts?`${esc(a.parts)} parts so far`:a.think||!a.chars?`${sv?sv.name:'The AI'} is thinking it through`:'Writing the plan';$('d-stat').lastChild.textContent=(m?m+' min ':'')+s+' s'}
  if((d||on)&&!dv){dv=view3d($('d-view'))}
  if(dv){if(d){const k=a.ver+'';if(k!==dver){const first=!dver||d.partial===false;dver=k;dv.show({draft:1,v:k},dv.seen);dv.seen=true}}else if(on&&dv.seen!==0){dv.free();dv=view3d($('d-view'));dv.seen=0;$('d-view').querySelector('.load').textContent='The design appears here as it\'s written'}}
  if(!d&&!on&&dv){dv.free();dv=null;dver=''}
  const k=J([d,on]);const b=$('d-info');if(b.dataset.k!==k){b.dataset.k=k;b.textContent='';if(d&&!on){b.append(el('h2','',d.name||'Your design'),el('p','say',(d.about?d.about+' ':'')+`${d.w} by ${d.d}, ${d.h} high.`));
      const n=[...(d.notes||[])],w=(d.swaps||[]);if(n.length||w.length){const l=[...n,...w.map(x=>`there's no such block, so ${x}`)];b.append(el('details','',el('summary','',l.length===1?'1 thing to look at':l.length+' things to look at'),el('ul','say',l.slice(0,12).map(t=>el('li','',t[0].toUpperCase()+t.slice(1)))),ready?btn('plain','Ask it to fix these',()=>start('Fix these problems: '+l.slice(0,20).join('; '),true)):null))}}}
  $('d-ref').textContent=ready?'Make this change':'Copy the prompt for this change';$('d-ref').onclick=()=>{const t=$('ref').value;if(!t.trim()){fault('Describe the change first.');return}ready?start(t,true):manual(t,true)};
}
async function start(ask,refine){fault('');await post('/w/calm');const r=await post('/w/ai/start',{Ask:ask,Refine:refine});if(!r.error)$('ref').value='';dver='';design()}
$('ideas').append(...ideas.map(t=>btn('',t,()=>{$('ask').value=t})));$('ideas').className='ideas';
$('d-stop').onclick=()=>post('/w/ai/stop');$('d-man').onclick=()=>manual($('ask').value,false);$('aiset').onclick=()=>aiSheet();
$('d-build').onclick=async()=>{const n=W.ai.draft.name||'My design',r=await post('/w/ai/keep');if(r.error)return;const x=await addIt({kind:'lib',id:r.entry},n);if(x.error)return;tab('world');focusOn(x.added);sel=0;if(S&&S.joined)build();else{render();consoleSheet()}};
$('d-add').onclick=async()=>{const n=W.ai.draft.name||'My design',r=await post('/w/ai/keep');if(r.error)return;const x=await addIt({kind:'lib',id:r.entry},n);if(!x.error){sel=x.added;tab('world');focusOn(sel)}};
$('d-file').onclick=e=>exportIt({What:'draft'},e.target);$('d-new2').onclick=()=>{sheet('Start a new design?',el('p','','This one stays in your library if you added it to your map or saved it.'),btn('go','Save this one and start again',async()=>{const r=await post('/w/ai/keep');if(!r.error){shut();await post('/w/ai/clear');design()}}),btn('plain','Start again without saving',async()=>{shut();await post('/w/ai/clear');design()}))};
$('d-full').onclick=()=>openFull({draft:1,v:W.ai.ver},{title:W.ai.draft.name});
function manual(ask,refine){
  if(!ask.trim()){fault('Describe what you\'d like first.');return}
  const t=Object.assign(el('textarea'),{placeholder:'Paste the reply here'}),c=btn('go','Copy the prompt',async()=>{const p=await fetch('/w/ai/prompt?'+q({ask,refine:refine?1:''}),{headers:hd}).then(r=>r.text());copy(p);c.textContent='Copied'});
  const use=async()=>{const r=await post('/w/ai/paste',{Text:t.value,Ask:ask});if(!r.error){$('ref').value='';shut();dver='';design()}};
  sheet('Use any AI chat',el('p','say','No key needed. This works with the Claude, ChatGPT or Gemini app.'),el('p','','1. Copy the prompt. It holds your request and everything the AI needs to know about building.'),c,el('p','','2. Paste it into a new chat, wait for the whole reply, and copy that.'),el('p','','3. Come back and paste it here.'),A&&A.paste?btn('plain','Paste the reply',()=>{t.value=A.paste();if(t.value.trim())use()}):null,t,btn('plain','Build the picture',use));
}
function aiSheet(){
  const a=W.ai,b=sheet('AI settings',el('div','gap'));const body=b.lastChild;let models=null,err='';
  const draw=()=>{const a=W.ai,p=a.provider,sv=a.services.find(s=>s.id===p);body.textContent='';
    body.append(el('p','say','MapDrop can design with any of these. You need an API key, which is billed by use and separate from a chat subscription. If you only have the app, use Copy the prompt instead.'));
    const s=el('div','seg',a.services.map(x=>{const c=btn('',x.name,async()=>{models=null;err='';await post('/w/conf',{Provider:x.id});draw();if(W.ai.keys[x.id])list()});c.setAttribute('aria-pressed',String(p===x.id));return c}));body.append(s);if(!sv){gap(body);return}
    if(p==='other'){const u=Object.assign(el('input','field'),{value:a.url,placeholder:'https://openrouter.ai/api/v1',inputMode:'url',autocapitalize:'off'});u.onchange=async()=>{await post('/w/conf',{URL:u.value});draw()};body.append(el('label','f',"The service's web address (it must work like OpenAI's)",u))}
    const has=a.keys[p],k=Object.assign(el('input','field'),{type:'password',autocomplete:'off',autocapitalize:'off',spellcheck:false,placeholder:has?'Saved, '+has:'Paste your key'});
    const save=async()=>{const v=k.value.trim();if(!v)return;k.value='';await post('/w/conf',{Key:v});draw();list()};k.onchange=save;
    body.append(el('label','f',(p==='other'?'Service':sv.name)+' API key',k),el('div','two',sv.keys?btn('plain','Get a key',()=>A&&A.open?A.open(sv.keys):open(sv.keys,'_blank','noopener')):el('span'),A&&A.paste?btn('plain','Paste key',()=>{k.value=A.paste();save()}):el('span')),el('p','say','Kept only in this app on your phone, and only sent to '+(p==='other'?'that service':sv.name)+'.'));
    if(has||p==='other'){
      if(models){const m=Object.assign(el('select','field'),{});m.append(...models.map(x=>Object.assign(el('option','',x.name===x.id?x.id:x.name),{value:x.id})));m.value=a.model;m.onchange=()=>post('/w/conf',{Model:m.value});body.append(el('label','f','Model. Stronger ones build better, and cost more.',m))}
      else body.append(el('p','say',err?'':'Getting the list of models'));
      if(err){const [x,...y]=err.split('\n');body.append(el('div','fault',el('p','',x),y.length?el('small','',y.join(' ')):null),btn('plain','Try again',list))}
      if(has)body.append(btn('link','Forget this key',async()=>{models=null;await post('/w/conf',{Key:''});draw()}));
      if(models&&a.model)body.append(btn('go','Done',()=>{shut();design()}));
    }gap(body)};
  const gap=b=>[...b.children].forEach((c,i)=>{if(i)c.style.marginTop='14px'});
  const list=async()=>{err='';models=null;draw();const r=await fetch('/w/ai/models',{method:'POST',headers:hd}).then(r=>r.json()).catch(()=>({error:'MapDrop stopped answering.'}));if(r.error)err=r.error;else{models=r.models||[];if(!models.length)err='That key can\'t use any models that write text.';else if(!models.some(m=>m.id===W.ai.model))await post('/w/conf',{Model:r.suggest})}if(!$('sheet').hidden)draw()};
  draw();if(a.provider&&(a.keys[a.provider]||a.provider==='other'&&a.url))list();
}

// ---- a course of blocks under each screen's title, so every tab has a look of its own
function courses(){
  let n=5;const rnd=()=>(n=(n*16807)%2147483647)/2147483647,rgb=(c,k)=>`rgb(${c.map(v=>Math.max(0,Math.min(255,v*k|0)))})`;
  const strip=(w,h,f)=>{const c=document.createElement('canvas');c.width=w;c.height=h;const g=c.getContext('2d');for(let y=0;y<h;y++)for(let x=0;x<w;x++){const p=f(x,y);if(p){g.fillStyle=p;g.fillRect(x,y,1,1)}}return`url(${c.toDataURL()})`};
  const dirt=[122,86,58],edge=Array.from({length:64},()=>3+(rnd()*2.4|0)),spine=Array.from({length:64},()=>[rnd()*4|0,.85+rnd()*.3]),wool=[[226,92,84],[255,201,77],[108,196,255],[143,227,140],[255,143,184],[199,155,255]];
  const looks={world:(x,y)=>rgb(y<edge[x]?[112,190,78]:dirt,.88+rnd()*.24),
    builds:(x,y)=>{const r=y>>2,u=(x+(r&1)*4)&7;return y%4===3||u===7?rgb([214,190,170],.82):rgb([204,98,70],.86+((x+(r&1)*4>>3)*7+r*5)%4*.08)},
    library:(x,y)=>{if(y===0||y===7)return rgb([176,132,80],.9+rnd()*.16);const b=spine[x>>1<<1],c=[[196,64,56],[70,130,190],[92,160,84],[236,186,80]][b[0]];return y===1&&b[1]>1.05?rgb([60,40,26],1):rgb(c,b[1]*(x&1?.8:1))},
    cmd:(x,y)=>rgb(wool[(x>>3)%6],(.92+rnd()*.12)*((x&7)===7||y===7?.8:1)),
    more:(x,y)=>{const s=[142,146,150],q=(x*7+y*13)%23,b=(x>>3)%4;return q<3&&y>1&&y<6?rgb([[108,226,214],[255,201,77],[230,74,60],[92,214,120]][b],.95+rnd()*.12):rgb(s,(.86+rnd()*.24)*((x&7)===7||y===7?.84:1))}};
  for(const k in looks)document.documentElement.style.setProperty('--co-'+k,strip(k==='cmd'?48:64,8,looks[k]));
}

// ---- keeping up to date
let polling=null,was=false;
function poll(){return polling||(polling=(async()=>{try{const s=await fetch('/w/state',{headers:hd}).then(r=>r.json());W=s;if(lit())settle(W.live);paintNames();Xt.strip();
    if(A&&A.running&&(s.on||was)){A.running(s.on,s.on&&s.part?Math.floor(100*s.part.share):0)}was=s.on;
    if(tabNow==='world'||tabNow==='builds')render();else if(tabNow==='more')more();else if(tabNow==='library')library();else if(tabNow==='design')design();else if(tabNow==='cmd'||tabNow==='player'){paintCons();document.querySelectorAll('#t-cmd .faults,#t-player .faults').forEach(showFault);await cmds.tick()}
    for(const e of document.querySelectorAll('#sheet .faults'))showFault(e)}catch(e){dockKey=topKey=listKey=moreKey='';if(!/fetch/i.test(e.message))console.error('MapDrop screen: '+e.message)}polling=null})())}
(async()=>{
  document.querySelectorAll('#tabs button').forEach(b=>{b.prepend(el('i','',svg(I[b.dataset.i])));b.onclick=()=>tab(b.dataset.t)});$('fit').append(svg(I.fit));$('who').append(svg(I.me),el('span','','Players'));$('areab').append(svg(I.area),el('span','','Area'));$('undob').append(svg(I.undo),el('span','','Undo'));$('undob').onclick=()=>Ar.undo();$('drawb').append(svg(I.pen),el('span','','Draw'));$('snapb').append(svg(I.snap),el('span','','Snap on'));$('snapb').onclick=()=>Dr.setSnap();$('drawb').onclick=()=>{if(Dr.on())Dr.stop();else{Ar.stop();asks++;sel=0;spot=null;man='';Dr.start()}};$('areab').onclick=()=>{if(Dr.on())Dr.stop();if(!lit()){areaWhy();return}if(Ar.on())Ar.stop();else{asks++;const p=spot;sel=0;spot=null;Ar.start(p?p.x:cam.x,p?p.z:cam.z,cam.k,cv.clientWidth,cv.clientHeight)}render()};$('zin').append(svg(I.plus));$('zout').append(svg(I.minus));
  cat=await fetch('/w/catalog',{headers:hd}).then(r=>r.json());await poll();
  $('p-back').append(svg(I.back));$('p-back').onclick=()=>tab('cmd');$('d-back').append(svg(I.back));$('d-back').onclick=()=>tab('library');for(const b of $('c-seg').children)b.onclick=()=>cmds.setPane(b.dataset.k);for(const b of $('p-seg').children)b.onclick=()=>cmds.setView(b.dataset.k);
  courses();tab('world');Xt.look();window.seen=()=>{Xt.back();Xt.look();poll()};window.noInstall=()=>Xt.back('This phone has no installer that MapDrop can use.');document.addEventListener('visibilitychange',()=>{if(!document.hidden)seen()});
  follow();
  (async function loop(){await poll();setTimeout(loop,W&&W.live&&!W.on&&tabNow==='world'&&W.live.players.some(p=>p.x!=null)||cmds.busy||W&&W.live&&(tabNow==='cmd'||tabNow==='player')?500:W&&(W.on||W.ai.on)?700:1100)})();
})();
})();
