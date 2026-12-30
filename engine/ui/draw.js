// Drawing on the Live Map: a line under one finger becomes a road, river, wall, railway or roller coaster.
function Draw({el,btn,svg,hd,J,q,T,I,esc,world,state,poll,paint,fault,open3d}){
  Object.assign(I,{pen:'M4 20l1-4L16 5l3 3L8 19zM13 8l3 3',road:'M8 21L10 3M16 21L14 3M12 5v2M12 11v2M12 17v2',river:'M3 7c3-2.500 6-2.500 9 0s6 2.500 9 0M3 12c3-2.500 6-2.500 9 0s6 2.500 9 0M3 17c3-2.500 6-2.500 9 0s6 2.500 9 0',wall:'M4 20V7h3v3h3V7h4v3h3V7h3v13zM10 20v-5h4v5',rail:'M8 3v18M16 3v18M5 6h14M5 11h14M5 16h14M5 20h14',coaster:'M2 19c4 0 4-13 8-13s3 9 6 9 3-5 6-5M10 6v14M16 15v5M5 16v4M20 10v10',redo:'M4 11a8 8 0 1 1 2.3 6M4 4v7h7'});
  const $=id=>document.getElementById(id),raw=b=>fetch('/w/draw',{method:'POST',headers:hd,body:J(b)}).then(r=>r.json()).catch(()=>({error:'MapDrop stopped answering. Close the app and open it again.'}));
  const KINDS=[
    {k:'road',n:'Road',c:'#c9b48a',i:'#ffc94d',styles:['Country lane','Cobbled street','Modern road'],sizes:s=>s==='Modern road'?[['Narrow',7],['Medium',9],['Wide',11]]:[['Narrow',3],['Medium',5],['Wide',7]],lamps:1},
    {k:'river',n:'River',c:'#4f9fd8',i:'#6cc4ff',styles:['Quiet stream','Rocky river'],sizes:()=>[['Stream',5],['River',9],['Wide river',15]]},
    {k:'wall',n:'Wall',c:'#a9b0b3',i:'#c7d6d8',styles:['Grey castle','Dark castle','Desert fort','Timber stockade','Garden wall'],sizes:()=>[['Low',0],['Medium',1],['Tall',2]],lamps:1,gate:1},
    {k:'rail',n:'Railway',c:'#b98a5a',i:'#ffab6b',styles:['Country railway','Timber trestle'],lamps:1},
    {k:'coaster',n:'Coaster',c:'#ff7d6b',i:'#ff8fb8',styles:['Red steel','Old timber','Night flight'],sizes:()=>[['Gentle',0],['Thrilling',1],['Wild',2]],lamps:1}];
  const MOST=1500,set={};for(const k of KINDS)set[k.k]={style:k.styles[0],size:k.k==='road'?1:k.k==='river'?0:1,lamps:true,gate:true};
  let up=false,kind=KINDS[0],line=null,live=false,loop=false,plan=null,busy=false,err='',key='',tries=0;
  const long=()=>{let t=0;for(let i=1;i<line.length;i++)t+=Math.hypot(line[i][0]-line[i-1][0],line[i][1]-line[i-1][1]);return t+(loop?Math.hypot(line[0][0]-line.at(-1)[0],line[0][1]-line.at(-1)[1]):0)};
  const wide=()=>{const s=set[kind.k],z=kind.sizes&&kind.sizes(s.style)[s.size];return kind.k==='road'||kind.k==='river'?z[1]:kind.k==='wall'?(s.style==='Garden wall'?1:5):3};
  const ask=()=>{const s=set[kind.k],z=kind.sizes&&kind.sizes(s.style)[s.size];return{kind:kind.k,style:s.style,wide:z?z[1]:0,pts:line,loop,lamps:!!kind.lamps&&s.lamps,gate:!!kind.gate&&s.gate}};
  const forget=()=>{if(plan){plan=null;raw({do:'drop'})}err=''};
  const on=()=>up;
  function start(){up=true;line=null;forget();key='';paint()}
  function stop(){up=false;line=null;live=false;busy=false;tries++;forget();key='';paint()}
  // back undoes one step: the worked-out line, then the line, then the tool.
  function back(){if(busy){tries++;busy=false}else if(plan)forget();else if(line)line=null;else{stop();return}key='';paint()}

  // ---- the line under the finger
  function down(x,z,px,pz,X,Z){
    if(busy||plan)return false;err='';
    if(!line){line=[[x,z]];live=true;loop=false;return true}
    const near=p=>Math.hypot(X(p[0])-px,Z(p[1])-pz)<34;if(near(line.at(-1))||near(line[0])&&line.reverse()){live=true;loop=false;return true}
    return false;
  }
  function move(x,z,k){
    if(!live)return;const p=line.at(-1);if(Math.hypot(x-p[0],z-p[1])<Math.max(.8,3/k))return;
    if(long()<MOST)line.push([Math.round(x*10)/10,Math.round(z*10)/10]);tell(k)}
  function lift(k){
    if(!live)return;live=false;const n=long(),gap=Math.hypot(line[0][0]-line.at(-1)[0],line[0][1]-line.at(-1)[1]);
    if(n<12){line=null;err=n<2?'':'That\'s too short. Draw at least 12 blocks.'}else loop=n>60&&gap<Math.max(7,32/k);key='';
  }
  const tell=()=>{const e=$('dr-say');if(!e)return;if(!e.style.minHeight)e.style.minHeight=e.offsetHeight+'px';e.textContent=line?`${esc(Math.round(long()))} blocks${long()>=MOST?'. That\'s as long as it can go.':''}`:''};

  // ---- on the map
  function draw(g,X,Z,k){
    if(!up||!line)return;
    if(plan&&plan.img){if(plan.img.ok){g.imageSmoothingEnabled=k<1;g.drawImage(plan.img,X(plan.x),Z(plan.z),plan.w*k,plan.d*k)}else path(g,X,Z,k,.5);return}
    path(g,X,Z,k,1);if(live||busy)return;
    if(!loop)for(const p of [line[0],line.at(-1)]){const x=X(p[0]),z=Z(p[1]),box=(n,c)=>{g.fillStyle=c;g.fillRect(x-n,z-n+4,2*n,2*n-8);g.fillRect(x-n+4,z-n,2*n-8,2*n)};box(15,'#14262c');box(12,'#f4c553');g.fillStyle='#14262c';g.fillRect(x-7,z-1.5,14,3);g.fillRect(x-1.5,z-7,3,14)}
  }
  function path(g,X,Z,k,a){
    const go=()=>{g.beginPath();line.forEach((p,i)=>i?g.lineTo(X(p[0]),Z(p[1])):g.moveTo(X(p[0]),Z(p[1])));if(loop)g.closePath();g.stroke()},w=Math.max(5,wide()*k);
    g.save();g.globalAlpha=a;g.lineCap=g.lineJoin='round';g.lineWidth=w+5;g.strokeStyle='#14262c';go();g.lineWidth=w;g.strokeStyle=kind.c;go();g.lineWidth=1.500;g.setLineDash([7,7]);g.strokeStyle='rgba(255,255,255,.85)';go();g.restore();
  }

  // ---- the bar under it
  async function work(){
    const n=++tries;busy=true;err='';key='';bar();paint();const r=await raw({do:'plan',...ask()});if(n!==tries)return;busy=false;key='';
    if(r.error)err=r.error.split('\n').join(' ');else{plan=r;const i=new Image();i.onload=()=>{i.ok=1;paint()};i.src='/w/top.png?'+q({t:T,draw:r.id,bare:1});plan.img=i}
    paint();
  }
  async function build(){
    busy=true;key='';bar();const a=ask(),r=await raw({do:'build',...a});busy=false;if(r.error){err=r.error.split('\n').join(' ');key='';paint();return}
    up=false;line=null;plan=null;key='';await poll();paint();
  }
  function bar(){
    if(live)return; // the map would shift under the finger if this changed height
    const s=set[kind.k],j=state()&&state().joined,k=J([kind.k,s,!!line,plan&&plan.id,busy,err,j]);if(k===key)return;key=k;const e=$('tb-draw');
    const pick=(t,on,f,c)=>{const b=btn(c||'',t,()=>{f();err='';key='';paint()});b.setAttribute('aria-pressed',String(!!on));return b},t=(ic,l,f,c)=>btn(c||'',[svg(I[ic]),el('span','',l)],f);
    const head=(n,x)=>el('div','tb-head',el('div','',Object.assign(el('b','',n),{id:'dr-name'}),Object.assign(el('span','',x),{id:'dr-say'})),btn('chip','Done',stop)),note=err?el('p','reply bad',el('span','',err)):null;
    if(plan){
      const g=btn('go',busy?'Starting':'Build it',build);g.disabled=busy||!j;
      e.replaceChildren(head(kind.styles.length>1?s.style:kind.n,plan.say[0].toUpperCase()+plan.say.slice(1)),...(plan.warn?[el('div','warnbox',plan.warn)]:[]),...(note?[note]:[]),
        el('div','tools three',t('cube','See in 3D',()=>open3d(plan.id,s.style)),t('edit','Change it',()=>{forget();key='';paint()}),t('redo','Draw again',()=>{forget();line=null;key='';paint()})),g);return}
    const kinds=el('div','tools five',...KINDS.map(x=>{const b=pick([svg(I[x.k]),el('span','',x.n)],x===kind,()=>{kind=x});b.style.setProperty('--i',x.i);b.disabled=busy;return b})),
      style=el('div','seg',...kind.styles.map(x=>pick(x,x===s.style,()=>{s.style=x}))),more=el('div','seg even',...(kind.sizes?kind.sizes(s.style).map((z,i)=>pick(z[0],i===s.size,()=>{s.size=i})):[]),...(kind.gate?[pick('Gate',s.gate,()=>{s.gate=!s.gate},'tog')]:[]),...(kind.lamps?[pick('Lamps',s.lamps,()=>{s.lamps=!s.lamps},'tog')]:[])),
      g=btn('go',busy?'Reading the land':line?'See how it fits':'Draw a line on the map',work);g.disabled=busy||!line||!j;
    e.replaceChildren(head(line?`${kind.n}${loop?', joined up':''}`:'Draw it',line?`${esc(Math.round(long()))} blocks. Drag either end to carry on.`:'One finger draws. Two fingers move the map.'),...(note?[note]:[]),kinds,style,more,line?el('div','pair',btn('plain','Draw again',()=>{line=null;err='';key='';paint()}),g):g);
    const at=style.querySelector('[aria-pressed=true]');if(at)style.scrollLeft=Math.max(0,at.offsetLeft-60);
  }
  return{on,start,stop,back,down,move,lift,draw,bar,live:()=>live,key:()=>[up,kind.k,set[kind.k],line&&line.length,line&&line.at(-1),loop,live,busy,plan&&plan.id,plan&&plan.img&&plan.img.ok]};
}
