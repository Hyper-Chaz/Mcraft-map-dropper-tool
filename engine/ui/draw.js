// Drawing on the Live Map: a line under one finger becomes a road, river, wall, railway or roller coaster.
// With no world to see, it draws on the plan instead, and what's drawn waits there until it's built.
function Draw({el,btn,svg,hd,J,q,T,I,esc,world,state,poll,paint,fault,open3d,lit,joinBtn}){
  Object.assign(I,{snap:'M4 20L20 4M4 20v-6M4 20h6M20 4h-6M20 4v6',pen:'M4 20l1-4L16 5l3 3L8 19zM13 8l3 3',road:'M8 21L10 3M16 21L14 3M12 5v2M12 11v2M12 17v2',river:'M3 7c3-2.500 6-2.500 9 0s6 2.500 9 0M3 12c3-2.500 6-2.500 9 0s6 2.500 9 0M3 17c3-2.500 6-2.500 9 0s6 2.500 9 0',wall:'M4 20V7h3v3h3V7h4v3h3V7h3v13zM10 20v-5h4v5',rail:'M8 3v18M16 3v18M5 6h14M5 11h14M5 16h14M5 20h14',coaster:'M2 19c4 0 4-13 8-13s3 9 6 9 3-5 6-5M10 6v14M16 15v5M5 16v4M20 10v10',redo:'M4 11a8 8 0 1 1 2.3 6M4 4v7h7'});
  const $=id=>document.getElementById(id),raw=b=>fetch('/w/draw',{method:'POST',headers:hd,body:J(b)}).then(r=>r.json()).catch(()=>({error:'MapDrop stopped answering. Close the app and open it again.'}));
  const KINDS=[
    {k:'road',n:'Road',c:'#c9b48a',i:'#ffc94d',styles:['Country lane','Cobbled street','Modern road'],sizes:s=>s==='Modern road'?[['Narrow',7],['Medium',9],['Wide',11]]:[['Narrow',3],['Medium',5],['Wide',7]],lamps:1},
    {k:'river',n:'River',c:'#4f9fd8',i:'#6cc4ff',styles:['Quiet stream','Rocky river'],sizes:()=>[['Stream',5],['River',9],['Wide river',15]]},
    {k:'wall',n:'Wall',c:'#a9b0b3',i:'#c7d6d8',styles:['Grey castle','Dark castle','Desert fort','Timber stockade','Garden wall'],sizes:()=>[['Low',0],['Medium',1],['Tall',2]],lamps:1,gate:1},
    {k:'rail',n:'Railway',c:'#b98a5a',i:'#ffab6b',styles:['Country railway','Timber trestle'],lamps:1},
    {k:'coaster',n:'Coaster',c:'#ff7d6b',i:'#ff8fb8',styles:['Red steel','Old timber','Night flight'],sizes:()=>[['Gentle',0],['Thrilling',1],['Wild',2]],lamps:1}];
  const MOST=1500,set={};for(const k of KINDS)set[k.k]={style:k.styles[0],size:k.k==='road'?1:k.k==='river'?0:1,lamps:true,gate:true};
  let snap=true; // whether nearly straight parts are tidied up
  let up=false,kind=KINDS[0],line=null,live=false,loop=false,plan=null,busy=false,err='',key='',tries=0,own=null,same=false,seen='';
  const kept=()=>world()&&world().world.lines||[],where=()=>J([world().world.id,!!lit()]),nameOf=l=>(KINDS.find(x=>x.k===l.ask.kind)||KINDS[0]).n;
  // neat is the line as it'll really go, with the straight parts made straight. It's shown in place of what the finger drew.
  let neat=null;const shown=()=>neat&&neat.of===line&&neat.snap===snap?neat.pts:line;
  async function neaten(){const l=line,s=snap;if(!l)return;const r=await raw({do:'tidy',...ask()});if(line===l&&snap===s&&!live&&r.pts){neat={of:l,pts:r.pts,snap:s};paint()}}
  const long=()=>{let t=0;for(let i=1;i<line.length;i++)t+=Math.hypot(line[i][0]-line[i-1][0],line[i][1]-line[i-1][1]);return t+(loop?Math.hypot(line[0][0]-line.at(-1)[0],line[0][1]-line.at(-1)[1]):0)};
  const wide=()=>{const s=set[kind.k],z=kind.sizes&&kind.sizes(s.style)[s.size];return kind.k==='road'||kind.k==='river'?z[1]:kind.k==='wall'?(s.style==='Garden wall'?1:5):3};
  const ask=()=>{const s=set[kind.k],z=kind.sizes&&kind.sizes(s.style)[s.size];return{id:own||undefined,plan:!lit(),kind:kind.k,style:s.style,wide:z?z[1]:0,pts:line,loop,snap:snap?undefined:'off',lamps:!!kind.lamps&&s.lamps,gate:!!kind.gate&&s.gate}};
  const forget=()=>{if(plan){plan=null;raw({do:'drop'})}err=''};
  const on=()=>up;
  function start(){up=true;line=null;own=null;seen=where();forget();key='';paint()}
  function stop(){up=false;line=null;own=null;live=false;busy=false;tries++;forget();key='';paint()}
  // open picks up something that's already on the plan, and shows how it fits.
  function open(id){
    const l=kept().find(l=>l.id===id);if(!l)return;const a=l.ask,s=set[a.kind];kind=KINDS.find(x=>x.k===a.kind);s.style=a.style;s.lamps=!!a.lamps;s.gate=!!a.gate;snap=a.snap!=='off';if(kind.sizes)s.size=Math.max(0,kind.sizes(s.style).findIndex(z=>z[1]===a.wide));
    up=true;own=id;line=a.pts.map(p=>[...p]);loop=!!a.loop;live=false;same=true;seen=where();forget();neaten();work();
  }
  // moved notices that the world has come into view, gone out of it, or that it's another map now.
  function moved(){
    if(!up||seen===where())return;const other=JSON.parse(seen)[0]!==world().world.id;seen=where();if(other||own&&!kept().some(l=>l.id===own)){stop();return}
    tries++;busy=false;live=false;const again=!!plan;forget();key='';if(again)work();
  }
  // snapped turns the tidying on or off. A line that's already there changes with it, so the two can be compared.
  const snapped=()=>snap;
  function setSnap(){if(busy||live)return;snap=!snap;neat=null;same=false;const again=!!plan;if(plan)forget();key='';if(line){neaten();if(again)work()}paint()}
  // back undoes one step: the worked-out line, then the line, then the tool.
  function back(){if(own&&(busy||plan)){stop();return}if(busy){tries++;busy=false}else if(plan)forget();else if(line)line=null;else{stop();return}key='';paint()}

  // ---- the line under the finger
  function down(x,z,px,pz,X,Z){
    if(busy||plan)return false;err='';
    if(!line){line=[[x,z]];live=true;loop=false;return true}
    const l=shown(),near=p=>Math.hypot(X(p[0])-px,Z(p[1])-pz)<34;if(near(l.at(-1))){line=[...l];live=true;loop=false;return true}if(near(l[0])){line=[...l].reverse();live=true;loop=false;return true}
    return false;
  }
  function move(x,z,k){
    if(!live)return;const p=line.at(-1);if(Math.hypot(x-p[0],z-p[1])<Math.max(.8,3/k))return;
    if(long()<MOST)line.push([Math.round(x*10)/10,Math.round(z*10)/10]);tell(k)}
  function lift(k){
    if(!live)return;live=false;same=false;const n=long(),gap=Math.hypot(line[0][0]-line.at(-1)[0],line[0][1]-line.at(-1)[1]);
    if(n<12){line=null;err=n<2?'':'That\'s too short. Draw at least 12 blocks.'}else{loop=n>60&&gap<Math.max(7,32/k);neaten()}key='';
  }
  const tell=()=>{const e=$('dr-say');if(!e)return;if(!e.style.minHeight)e.style.minHeight=e.offsetHeight+'px';e.textContent=line?`${esc(Math.round(long()))} blocks${long()>=MOST?'. That\'s as long as it can go.':''}`:''};

  // ---- on the map
  function draw(g,X,Z,k){
    if(!up||!line)return;
    if(plan&&plan.img){if(plan.img.ok){g.imageSmoothingEnabled=k<1;g.drawImage(plan.img,X(plan.x),Z(plan.z),plan.w*k,plan.d*k)}else path(g,X,Z,k,.5);return}
    path(g,X,Z,k,1);if(live||busy)return;const l=shown();
    if(!loop)for(const p of [l[0],l.at(-1)]){const x=X(p[0]),z=Z(p[1]),box=(n,c)=>{g.fillStyle=c;g.fillRect(x-n,z-n+4,2*n,2*n-8);g.fillRect(x-n+4,z-n,2*n-8,2*n)};box(15,'#14262c');box(12,'#f4c553');g.fillStyle='#14262c';g.fillRect(x-7,z-1.5,14,3);g.fillRect(x-1.5,z-7,3,14)}
  }
  // waiting shows what's on the plan and not built yet.
  function waiting(g,X,Z,k,w,h,label){
    for(const l of kept()){if(up&&l.id===own)continue;const a=l.ask,K=KINDS.find(x=>x.k===a.kind);path(g,X,Z,k,.86,l.path||a.pts,a.loop,K.c,a.kind==='road'||a.kind==='river'?a.wide:a.kind==='wall'?(a.style==='Garden wall'?1:5):3);
      const m=l.path||a.pts,p=m[m.length>>1],x=X(p[0]),z=Z(p[1]);if(!up&&k>.6&&x>0&&z>0&&x<w&&z<h)label(l.ask.style,x,z-26,'rgba(20,38,44,.86)',K.i)}
  }
  // at is the one under a finger.
  function at(px,pz,X,Z,k){
    let best=22,id='';for(const l of kept()){const p=l.path||l.ask.pts,n=p.length,r=(l.ask.kind==='road'||l.ask.kind==='river'?l.ask.wide:3)*k/2;
      for(let i=l.ask.loop?0:1;i<n;i++){const a=p[(i+n-1)%n],b=p[i],ax=X(a[0]),az=Z(a[1]),dx=X(b[0])-ax,dz=Z(b[1])-az,u=Math.max(0,Math.min(1,((px-ax)*dx+(pz-az)*dz)/(dx*dx+dz*dz||1))),d=Math.hypot(ax+u*dx-px,az+u*dz-pz)-r;if(d<best){best=d;id=l.id}}}
    return id;
  }
  // first is a line that was drawn earlier, crosses this one and isn't built yet. Bridges need it to be there.
  function first(){
    if(!own)return null;const side=(a,b,c)=>(b[0]-a[0])*(c[1]-a[1])-(b[1]-a[1])*(c[0]-a[0]),edges=(p,l)=>p.map((b,i)=>[p[(i||p.length)-1],b]).slice(l?0:1),mine=edges(line,loop);
    for(const l of kept()){if(l.id===own)return null;for(const[a,b]of edges(l.ask.pts,l.ask.loop))for(const[c,d]of mine)if(side(a,b,c)*side(a,b,d)<0&&side(c,d,a)*side(c,d,b)<0)return l}return null}
  function path(g,X,Z,k,a,line0=shown(),loop0=loop,c0=kind.c,w0=wide()){
    const line=line0,loop=loop0,go=()=>{g.beginPath();line.forEach((p,i)=>i?g.lineTo(X(p[0]),Z(p[1])):g.moveTo(X(p[0]),Z(p[1])));if(loop)g.closePath();g.stroke()},w=Math.max(5,w0*k);
    g.save();g.globalAlpha=a;g.lineCap=g.lineJoin='round';g.lineWidth=w+5;g.strokeStyle='#14262c';go();g.lineWidth=w;g.strokeStyle=c0;go();g.lineWidth=1.500;g.setLineDash([7,7]);g.strokeStyle='rgba(255,255,255,.85)';go();g.restore();
  }

  // ---- the bar under it
  async function work(){
    const n=++tries;busy=true;err='';key='';bar();paint();const r=await raw({do:'plan',...ask()});if(n!==tries)return;busy=false;key='';
    if(r.error)err=r.error.split('\n').join(' ');else{plan=r;const i=new Image();i.onload=()=>{i.ok=1;paint()};i.src='/w/top.png?'+q({t:T,draw:r.id,bare:1});plan.img=i}
    paint();
  }
  async function build(){
    busy=true;key='';bar();const a=ask(),r=await raw({do:'build',...a});busy=false;if(r.error){err=r.error.split('\n').join(' ');key='';paint();return}
    up=false;line=null;own=null;plan=null;key='';await poll();paint();
  }
  async function keep(){busy=true;key='';bar();const r=await raw({do:'keep',of:plan.id});busy=false;if(r.error){err=r.error.split('\n').join(' ');key='';paint();return}up=false;line=null;own=null;plan=null;key='';await poll();paint()}
  async function remove(){const id=own;stop();const r=await raw({do:'remove',id});if(r.error)fault(r.error);await poll();paint()}
  function bar(){
    if(live)return; // the map would shift under the finger if this changed height
    const s=set[kind.k],j=state()&&state().joined,L=!!lit(),k=J([kind.k,s,!!line,plan&&plan.id,busy,err,j,L,own,same,own&&state()&&[state().finding,(state().hosts||[]).length,world().liveOn]]);if(k===key)return;key=k;const e=$('tb-draw');
    const pick=(t,on,f,c)=>{const b=btn(c||'',t,()=>{f();same=false;err='';key='';paint();neaten()});b.setAttribute('aria-pressed',String(!!on));return b},t=(ic,l,f,c)=>btn(c||'',[svg(I[ic]),el('span','',l)],f);
    const head=(n,x)=>el('div','tb-head',el('div','',Object.assign(el('b','',n),{id:'dr-name'}),Object.assign(el('span','',x),{id:'dr-say'})),btn('chip','Done',stop)),note=err?el('p','reply bad',el('span','',err)):null;
    if(plan){
      const f=L&&first(),g=L?btn('go',busy?'Starting':'Build it',build):own&&same?joinBtn():btn('go',busy?'Adding it':own?'Keep this change':'Add to my map',keep);if(L||!(own&&same))g.disabled=busy||L&&!j;
      e.replaceChildren(head(kind.styles.length>1?s.style:kind.n,plan.say[0].toUpperCase()+plan.say.slice(1)),...(plan.warn?[el('div','warnbox',plan.warn)]:[]),...(f?[el('div','warnbox',el('p','',`Your ${nameOf(f).toLowerCase()} crosses this and isn't built yet. Build that one first, so this one fits round it.`),btn('',`Show the ${nameOf(f).toLowerCase()}`,()=>open(f.id)))]:[]),...(note?[note]:[]),...(L||world().world.flat?[]:[el('p','say','Shown on level ground. Brickie fits it to your real hills when he builds it.')]),
        el('div','tools three',t('cube','See in 3D',()=>open3d(plan.id,s.style)),t('edit','Change it',()=>{forget();key='';paint()}),own?t('bin','Remove',remove,'bad'):t('redo','Draw again',()=>{forget();line=null;key='';paint()})),g);return}
    const kinds=el('div','tools five',...KINDS.map(x=>{const b=pick([svg(I[x.k]),el('span','',x.n)],x===kind,()=>{kind=x});b.style.setProperty('--i',x.i);b.disabled=busy;return b})),
      style=el('div','seg',...kind.styles.map(x=>pick(x,x===s.style,()=>{s.style=x}))),more=el('div','seg even',...(kind.sizes?kind.sizes(s.style).map((z,i)=>pick(z[0],i===s.size,()=>{s.size=i})):[]),...(kind.gate?[pick('Gate',s.gate,()=>{s.gate=!s.gate},'tog')]:[]),...(kind.lamps?[pick('Lamps',s.lamps,()=>{s.lamps=!s.lamps},'tog')]:[])),
      g=btn('go',busy?(L?'Reading the land':'Working it out'):line?'See how it fits':'Draw a line on the map',work);g.disabled=busy||!line||L&&!j;
    e.replaceChildren(head(line?`${kind.n}${loop?', joined up':''}`:L?'Draw it':'Draw on your plan',line?`${esc(Math.round(long()))} blocks.${loop?'':' Drag either end to carry on.'}`:'One finger draws. Two fingers move the map.'),...(note?[note]:[]),kinds,style,more,line?el('div','pair',btn('plain','Draw again',()=>{line=null;err='';key='';paint()}),g):g);
    const at=style.querySelector('[aria-pressed=true]');if(at)style.scrollLeft=Math.max(0,at.offsetLeft-60);
  }
  return{on,start,stop,snapped,setSnap,back,down,move,lift,draw,bar,open,moved,waiting,at,nameOf,live:()=>live,key:()=>[kept().map(l=>[l.id,l.say,l.ask.style,l.ask.pts.length]),up,own,snap,neat&&neat.pts.length,kind.k,set[kind.k],line&&line.length,line&&line.at(-1),loop,live,busy,plan&&plan.id,plan&&plan.img&&plan.img.ok]};
}
