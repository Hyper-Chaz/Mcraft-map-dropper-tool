// Merging two maps that overlap: the join between them is drawn on the map, and can be dragged anywhere on the ground
// they share. Nothing on the plan changes until it's kept.
function Merge({el,btn,svg,hd,J,q,T,I,esc,world,poll,paint,fault,open3d,show,picked}){
  Object.assign(I,{merge:'M8 4v5l4 4v7M16 4v5l-4 4M5 7l3-3 3 3M13 7l3-3 3 3',split:'M12 4v6l-5 5v5M12 10l5 5v5M4 17l3 3 3-3M14 17l3 3 3-3',link:'M5 19a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM19 9a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM7 17h7a3 3 0 0 0 0-6h-4a3 3 0 0 1 0-6h7',road2:'M8 21L10 3M16 21L14 3M12 5v2M12 11v2M12 17v2',again:'M4 11a8 8 0 1 1 2.3 6M4 4v7h7'});
  const $=id=>document.getElementById(id),raw=b=>fetch('/w/merge',{method:'POST',headers:hd,body:J(b)}).then(r=>r.json()).catch(()=>({error:'MapDrop stopped answering. Close the app and open it again.'}));
  const fresh=()=>({soft:18,pins:[],links:[],paths:true,skip:[],keep:[]});
  let up=false,who=null,ask=fresh(),plan=null,img=null,busy=false,err='',key='',tries=0,held=null,line=null,link=null,which=0,home='',late=0,saving=false;
  const on=()=>up,at0=()=>world()?world().world.id:'';
  const reset=()=>{plan=img=held=line=link=null;busy=false;err='';key='';which=0;clearTimeout(late)};
  function start(o){up=true;who=o;ask=fresh();reset();home=at0();work(!!o.of)}
  function stop(){if(!up)return;up=false;tries++;reset();raw({do:'drop'});paint()}
  function back(){if(link){link=null;key='';paint()}else stop()}
  // moved closes the tool if the maps it was for have gone.
  function moved(){if(!up)return;const l=world().world.items,has=id=>l.some(i=>i.id===id);if(home!==at0()||world().on||(who.of?!has(who.of):!has(who.a)||!has(who.b)))stop()}

  async function work(again){
    const n=++tries;busy=true;err='';key='';bar();paint();
    const r=await raw({do:'plan',...who,...ask,again:!!again});if(n!==tries||!up)return;busy=false;key='';line=null;
    if(r.error){err=r.error.split('\n').join(' ');if(!plan){const t=r.error;stop();fault(t);return}}
    else{const first=!plan;plan=r;const a=r.ask;ask={soft:a.soft,pins:a.pins||[],links:a.links||[],paths:!!a.paths,skip:a.skip||[],keep:a.keep||[]};which=Math.min(which,Math.max(0,r.clashes.length-1));
      const i=new Image();i.onload=()=>{i.ok=1;if(n===tries||!img)img=i;paint()};i.at=r;i.src='/w/top.png?'+q({t:T,merge:r.id,bare:1});if(!img)img=i;if(first)show({x:r.in.X1-14,z:r.in.Z1-14,w:r.in.X2-r.in.X1+28,d:r.in.Z2-r.in.Z1+28})}
    paint();
  }

  // ---- the line under the finger
  const near=(l,px,pz,X,Z)=>{let best=34,at=null;l.forEach((s,i)=>s.forEach((p,j)=>{const d=Math.hypot(X(p[0])-px,Z(p[1])-pz);if(d<best){best=d;at=[i,j]}}));return at};
  function down(x,z,px,pz,X,Z){
    if(!plan||busy||link)return false;const at=near(plan.line,px,pz,X,Z);if(!at)return false;
    held={at,x,z,from:plan.line[at[0]][at[1]],to:null};line=plan.line;return true;
  }
  function move(x,z){
    if(!held)return;const b=plan.in,c=(v,a,e)=>Math.max(a+3,Math.min(e-2,v)),f=held.from,tx=c(f[0]+x-held.x,b.X1,b.X2),tz=c(f[1]+z-held.z,b.Z1,b.Z2),dx=tx-f[0],dz=tz-f[1],far=Math.max(18,Math.hypot(dx,dz)*1.2);
    held.to=[tx,tz];line=plan.line.map((s,i)=>i!==held.at[0]?s:s.map(p=>{const d=Math.hypot(p[0]-f[0],p[1]-f[1])/far,k=Math.exp(-d*d);return[p[0]+dx*k,p[1]+dz*k]}));
  }
  function lift(){
    const h=held;held=null;if(!h)return;if(!h.to||Math.hypot(h.to[0]-h.from[0],h.to[1]-h.from[1])<2){line=null;return}
    const r=v=>Math.round(v*10)/10;ask.pins.push({fx:r(h.from[0]),fz:r(h.from[1]),x:r(h.to[0]),z:r(h.to[1])});work();
  }
  // tap picks the two ends of a path, or takes away one that's there.
  function tap(x,z,px,pz,X,Z){
    if(!plan||busy)return;x=Math.floor(x);z=Math.floor(z);const b=plan.in,ok=x>=plan.x&&z>=plan.z&&x<plan.x+plan.w&&z<plan.z+plan.d;
    if(link){if(!ok){err='Tap nearer to the join.';key='';bar();return}err='';if(!link.at)link.at=[x,z];else{const a=link.at;link=null;if(Math.hypot(a[0]-x,a[1]-z)<4)err='Those two spots are too close together.';else{ask.links.push({x1:a[0],z1:a[1],x2:x,z2:z});work();return}}key='';bar();paint();return}
    for(const p of plan.paths){const m=p.pts[p.pts.length>>1];if(Math.hypot(X(m[0])-px,Z(m[1])-pz)<24){if(p.mine)ask.links.splice(mine(p),1);else ask.skip.push([p.x,p.z]);work();return}}
    const c=plan.clashes.findIndex(c=>x>=c.box.X1&&x<=c.box.X2&&z>=c.box.Z1&&z<=c.box.Z2);if(c>=0){which=c;key='';bar();paint()}
  }
  const mine=p=>{let b=0,n=1e9;ask.links.forEach((l,i)=>{const d=Math.hypot((l.x1+l.x2)/2-p.x,(l.z1+l.z2)/2-p.z);if(d<n){n=d;b=i}});return b};

  // ---- on the map
  function draw(g,X,Z,k){
    if(!up||!plan)return;
    if(img&&img.ok){const p=img.at;g.imageSmoothingEnabled=k<1;g.drawImage(img,X(p.x),Z(p.z),p.w*k,p.d*k)}
    const b=plan.in;g.save();g.setLineDash([3,6]);g.lineWidth=1.5;g.strokeStyle='rgba(238,246,243,.6)';g.strokeRect(X(b.X1),Z(b.Z1),(b.X2-b.X1+1)*k,(b.Z2-b.Z1+1)*k);g.restore();
    const run=(l,w,c,d)=>{g.save();g.lineCap=g.lineJoin='round';g.lineWidth=w;g.strokeStyle=c;if(d)g.setLineDash(d);g.beginPath();l.forEach((p,i)=>i?g.lineTo(X(p[0]),Z(p[1])):g.moveTo(X(p[0]),Z(p[1])));g.stroke();g.restore()};
    const box=(x,z,n,c)=>{g.fillStyle='#14262c';g.fillRect(x-n-2,z-n+2,2*n+4,2*n-4);g.fillRect(x-n+2,z-n-2,2*n-4,2*n+4);g.fillStyle=c;g.fillRect(x-n,z-n+3,2*n,2*n-6);g.fillRect(x-n+3,z-n,2*n-6,2*n)};
    plan.clashes.forEach((c,i)=>{const on=i===which,a=X(c.box.X1),e=Z(c.box.Z1),w=(c.box.X2-c.box.X1+1)*k,d=(c.box.Z2-c.box.Z1+1)*k;g.lineWidth=on?3:1.5;g.strokeStyle=on?'#ff8d78':'rgba(255,141,120,.7)';g.strokeRect(a,e,w,d)});
    for(const s of line||plan.line){run(s,8,'rgba(16,34,42,.85)');run(s,3.5,busy?'#aec7c8':'#f4c553')}
    if(!held&&!link)for(const p of plan.paths){const m=p.pts[p.pts.length>>1],x=X(m[0]),z=Z(m[1]);box(x,z,11,'#e6c79a');g.strokeStyle='#14262c';g.lineWidth=2.5;g.lineCap='round';g.beginPath();g.moveTo(x-4,z-4);g.lineTo(x+4,z+4);g.moveTo(x+4,z-4);g.lineTo(x-4,z+4);g.stroke()}
    if(held&&held.to)box(X(held.to[0]),Z(held.to[1]),12,'#f4c553');
    if(link&&link.at)box(X(link.at[0]+.5),Z(link.at[1]+.5),11,'#8fe07a');
  }

  // ---- the bar under it
  async function keep(){
    busy=saving=true;key='';bar();const r=await raw({do:'keep',id:plan.id});busy=saving=false;if(r.error){err=r.error.split('\n').join(' ');key='';paint();return}
    up=false;tries++;reset();await poll();picked(r.item);
  }
  async function split(id){const r=await raw({do:'split',of:id});if(r.error)fault(r.error);await poll();paint()}
  function bar(){
    if(held)return; // the map would shift under the finger if this changed height
    const e=$('tb-merge'),k=J([busy,saving,err,plan&&plan.id,ask,which,link]);if(k===key)return;key=k;
    const t=(ic,l,f,c,pr)=>{const b=btn(c||'',[svg(I[ic]),el('span','',l)],f);b.disabled=busy||!plan;if(pr!=null)b.setAttribute('aria-pressed',String(pr));return b};
    const head=(n,x)=>el('div','tb-head',el('div','',Object.assign(el('b','',n),{id:'mg-name'}),Object.assign(el('span','',x),{id:'mg-say'})),btn('chip',link?'Back':who.of?'Close':'Cancel',back)),note=err?el('p','reply bad',el('span','',err)):null;
    if(!plan){e.replaceChildren(head('Looking at both maps','Finding the best place to join them.'));return}
    if(link){e.replaceChildren(head(link.at?'Now tap the other spot':'Tap the first spot',link.at?'A path goes from the green mark to where you tap.':'Such as the end of a lane. Two fingers move the map.'),...(note?[note]:[]));return}
    const s=Object.assign(el('input'),{type:'range',min:4,max:32,value:ask.soft,id:'mg-soft'});s.setAttribute('aria-label','How gradual the join is');s.disabled=saving;s.oninput=()=>{ask.soft=+s.value;clearTimeout(late);late=setTimeout(work,350)};
    const c=plan.clashes[which],many=plan.clashes.length,pick=i=>{const b=btn('',plan.names[i],()=>{if(c.keep===i)return;ask.keep=ask.keep.filter(o=>Math.abs(o.x-c.x)>3||Math.abs(o.z-c.z)>3);ask.keep.push({x:c.x,z:c.z,side:i});work()});b.setAttribute('aria-pressed',String(c.keep===i));b.disabled=busy;return b};
    const warn=plan.warn+(plan.built?' Part of this is already in your world, so Brickie goes over that ground again when you build it.':''),touched=ask.pins.length||ask.links.length||ask.skip.length||ask.keep.length||ask.soft!==18||!ask.paths;
    const go=btn('go',saving?'Merging':busy?'Working it out':who.of?'Keep this change':'Merge them',keep);go.disabled=busy;
    e.replaceChildren(...[head('Drag the line to move it',plan.say),note,
      c?el('div','warnbox',el('p','',many>1?`${many} spots have a building from both maps. In spot ${which+1}, keep the one from:`:'Both maps have a building in one spot. Keep the one from:'),el('div','seg even',pick(0),pick(1),many>1?btn('nxt','Next',()=>{which=(which+1)%many;key='';bar();paint()}):null)):warn.trim()?el('div','warnbox',warn.trim()):null,
      el('label','soft',el('span','','Tight'),s,el('span','','Gradual')),
      el('div','tools',t('cube','See in 3D',()=>{const l=plan.line[0]||[[plan.x+plan.w/2,plan.z+plan.d/2]],m=l[l.length>>1];open3d(plan.id,Math.floor(m[0]-plan.all[0]),Math.floor(m[1]-plan.all[1]))}),t('link','Link spots',()=>{link={at:null};err='';key='';bar();paint()}),t('road2','Join paths',()=>{ask.paths=!ask.paths;ask.skip=[];work()},'tog',ask.paths),(b=>{b.disabled=b.disabled||!touched;return b})(t('again','Start again',()=>{ask=fresh();which=0;work()}))),go].filter(Boolean));
  }
  return{on,start,stop,back,moved,down,move,lift,tap,draw,bar,split,linking:()=>!!link,key:()=>[up,plan&&plan.id,img&&img.ok&&img.at.id,ask,which,link,busy,held&&held.to]};
}
