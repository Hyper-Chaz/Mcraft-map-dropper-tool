// Areas and places on the Live Map: drag a box, then save it, copy it, clear it, level it, fill it or swap its blocks.
function Area({el,btn,svg,hd,J,sheet,shut,I,esc,state,world,poll,paint,detail,view,tools,fault}){
  Object.assign(I,{area:'M4 8V4h4M16 4h4v4M20 16v4h-4M8 20H4v-4M10 4h4M10 20h4M4 10v4M20 10v4',copy:'M8 8h12v12H8zM16 8V4H4v12h4',broom:'M14 4l-4 9M6 13h9l2 7H4zM8 20v-3M12 20v-3',level:'M3 17h18M5 13l3-4 3 3 4-6 4 7',fill:'M4 11l8-7 7 8-8 7zM4 11h15M20 15c1.500 2 1.500 4 0 4s-1.500-2 0-4z',swap:'M4 8h14l-4-4M20 16H6l4 4',tree:'M12 21v-7M12 14c-5 0-7-3-5-6 0-3 3-5 5-5s5 2 5 5c2 3 0 6-5 6z',undo:'M4 9h10a5 5 0 0 1 0 10H8M4 9l4-4M4 9l4 4',flag:'M6 21V4h11l-3 4 3 4H6',keep:'M5 4h11l3 3v13H5zM8 4v5h7V4M8 20v-6h8v6'});
  const $=id=>document.getElementById(id),raw=(u,b)=>fetch(u,{method:'POST',headers:hd,body:J(b)}).then(r=>r.json()).catch(()=>({error:'MapDrop stopped answering. Close the app and open it again.'}));
  let box=null,held=null,key='',seen=null,blocks=null;const MAX=256;
  const W=()=>world(),live=()=>W()&&W().live&&W().live.squares.length,w=()=>box[2]-box[0]+1,d=()=>box[3]-box[1]+1,range=()=>`X ${box[0]} to ${box[2]}, Z ${box[1]} to ${box[3]}`,at=()=>box?{X1:box[0],Z1:box[1],X2:box[2],Z2:box[3]}:{};
  const ago=t=>{const s=Date.now()/1000-t;return s<90?'just now':s<5400?`${Math.round(s/60)} minutes ago`:s<129600?`${Math.round(s/3600)===1?'an hour':Math.round(s/3600)+' hours'} ago`:`${Math.round(s/86400)} days ago`};

  // ---- the box on the map
  const on=()=>!!box;
  function start(x,z,k,cw,ch){const n=Math.max(8,Math.min(48,Math.round(Math.min(cw,ch)/k*.42)));x=Math.floor(x);z=Math.floor(z);box=[x-(n>>1),z-(n>>1),x-(n>>1)+n-1,z-(n>>1)+n-1];key='';calm()}
  function stop(){box=null;held=null;key='';calm()}
  const calm=()=>{if(W()&&W().did){W().did=null;raw('/w/area',{Do:'calm'})}};
  const limit=()=>{for(const i of[0,1]){if(box[i]>box[i+2])[box[i],box[i+2]]=[box[i+2],box[i]]}};
  const corners=()=>[[box[0],box[1]],[box[2]+1,box[1]],[box[0],box[3]+1],[box[2]+1,box[3]+1]];
  function draw(g,X,Z){
    if(!box)return;const a=X(box[0]),b=Z(box[1]),c=X(box[2]+1),e=Z(box[3]+1);g.fillStyle='rgba(244,197,83,.16)';g.fillRect(a,b,c-a,e-b);g.lineWidth=5;g.strokeStyle='rgba(20,38,44,.75)';g.strokeRect(a,b,c-a,e-b);g.lineWidth=2.5;g.strokeStyle='#f4c553';g.strokeRect(a,b,c-a,e-b);
    for(const[x,z]of corners()){g.fillStyle='#f4c553';g.fillRect(X(x)-9,Z(z)-9,18,18);g.lineWidth=2.5;g.strokeStyle='#14262c';g.strokeRect(X(x)-9,Z(z)-9,18,18)}
  }
  function pins(g,X,Z,cw,ch,label){for(const p of W().places||[]){const a=X(p.x+.5),b=Z(p.z+.5);if(a<-60||b<-40||a>cw+60||b>ch+40)continue;g.beginPath();g.moveTo(a,b);g.lineTo(a,b-22);g.lineWidth=5;g.strokeStyle='#14262c';g.stroke();g.lineWidth=2.5;g.strokeStyle='#e6f0ee';g.stroke();g.fillStyle='#ff8d78';g.strokeStyle='#14262c';g.lineWidth=1.5;g.beginPath();g.moveTo(a,b-23);g.lineTo(a+15,b-18);g.lineTo(a,b-12);g.closePath();g.fill();g.stroke();label(p.name,a,b+4,'rgba(20,38,44,.86)','#ffc4b8')}}
  const placeNear=(px,pz,X,Z)=>(W().places||[]).find(p=>{const a=X(p.x+.5),b=Z(p.z+.5);return px>a-14&&px<a+20&&pz>b-30&&pz<b+24});
  // grab takes hold of a corner, or of the whole box. It says no if the finger is somewhere else, so the map moves instead.
  function grab(px,pz,X,Z,x,z){
    if(!box||W().on)return false;let best=30,i=-1;corners().forEach(([a,b],n)=>{const r=Math.hypot(X(a)-px,Z(b)-pz);if(r<best){best=r;i=n}});
    if(i<0&&!(x>=box[0]&&z>=box[1]&&x<=box[2]+1&&z<=box[3]+1))return false;held={i,x,z,from:[...box]};return true;
  }
  function pull(x,z){
    if(!held)return;const f=held.from,dx=Math.round(x-held.x),dz=Math.round(z-held.z);
    if(held.i<0)box=[f[0]+dx,f[1]+dz,f[2]+dx,f[3]+dz];
    else{const l=held.i%2===0,t=held.i<2;box=[...f];if(l)box[0]=Math.max(f[2]-MAX+1,Math.min(f[2],f[0]+dx));else box[2]=Math.min(f[0]+MAX-1,Math.max(f[0],f[2]+dx));if(t)box[1]=Math.max(f[3]-MAX+1,Math.min(f[3],f[1]+dz));else box[3]=Math.min(f[1]+MAX-1,Math.max(f[1],f[3]+dz))}
    $('ar-name').textContent=`${w()} by ${d()}`;$('ar-say').textContent=range();
  }
  const drop=()=>{if(held){held=null;calm();key=''}};

  // ---- doing things
  async function go(o,b){if(b)b.disabled=true;const r=await raw('/w/area',{...at(),...o});if(b)b.disabled=false;shut();if(r.error&&!box)fault(r.error);else if(r.error)said={bad:1,text:r.error.split('\n').join(' ')};else{said=null;if(W())W().did=null}key='';await poll();return!r.error}
  let said=null;
  async function look(b){ // what's in the box, read afresh if Brickie hasn't seen it
    const k=J(box);if(seen&&seen.k===k&&Date.now()-seen.t<15000)return seen.v;b&&b.append(el('p','say','Looking at what\'s there.'));const v=await raw('/w/area',{Do:'look',...at()});if(v.error){shut();said={bad:1,text:v.error.split('\n').join(' ')};key='';bar();return null}seen={k,t:Date.now(),v};return v}
  const warn=v=>[v.chests?el('div','warnbox',`${v.chests>1?`There are ${v.chests} chests or other containers`:'There\'s a chest or other container'} in here. Undo brings back the blocks, but not what was inside, so empty ${v.chests>1?'them':'it'} first.`):null];
  const step=(label,v,f)=>{const i=Object.assign(el('input'),{type:'number',value:v}),set=n=>{v=Math.max(-64,Math.min(319,Math.trunc(n||0)));i.value=v;f(v)};i.setAttribute('aria-label',label);i.onchange=()=>set(+i.value);return el('div','step',el('span','',label),btn('','−',()=>set(v-1),label+' down'),i,btn('','+',()=>set(v+1),label+' up'))};
  const tick=(t,v,f)=>{const c=Object.assign(el('input'),{type:'checkbox',checked:v});c.onchange=()=>f(c.checked);return el('label','tick',c,t)};
  const sheetFor=async(t,f)=>{const b=sheet(t,el('div','gap')),body=b.lastChild,v=await look(body);if(v&&body.isConnected){body.textContent='';f(body,v)}};
  const undoSay='You can undo this afterwards.';
  const field=(ph,v)=>{const i=Object.assign(el('input','field'),{placeholder:ph,maxLength:40,value:v||''});i.setAttribute('aria-label','Name');return i};
  function save(){
    const n=field('Name it, such as Home'),b=btn('go','Save this area',()=>go({Do:'save',Name:n.value},b));
    sheet('Save this area',el('p','say',`Keeps every block in this ${w()} by ${d()} area on your phone, from the bottom of the world to the sky. You can put it all back later. Mobs, and what's inside chests, aren't kept.`),n,b,btn('plain','See what\'s been saved',saved));
  }
  function saved(){
    const sv=W().saves||[],un=[...W().redos||[],...W().undos||[]],row=(x,f)=>btn('host',[el('b','',x.why?x.why.startsWith('undoing ')?'Redo '+x.why.slice(8):x.why[0].toUpperCase()+x.why.slice(1):x.name),el('small','',`${x.box.X2-x.box.X1+1} by ${x.box.Z2-x.box.Z1+1}, ${esc(x.n)} blocks, ${ago(x.at)}`)],f);
    sheet('Saved areas',el('div','gap',sv.length?sv.map(x=>row(x,()=>one(x))):el('p','say','Nothing saved yet for this world. On the Live Map, tap the dotted square, drag the box over something, then tap Save.'),
      un.length?el('h2','grp','Recent changes'):null,un.length?el('p','say','MapDrop keeps the last 12, so you can take them back.'):null,un.map(x=>row(x,()=>back(x)))));
  }
  const wrong=x=>{const s=state();return x.host&&s&&s.host&&s.host.world!==x.host?el('div','warnbox',`This was saved in "${x.host}", but you've joined "${s.host.world}".`):null};
  // builds that stand where x was, which putting x back would cut into
  const onIt=x=>W().world.items.filter(i=>i.built&&!i.terrain&&i.built.Box.X1<=x.box.X2&&i.built.Box.X2>=x.box.X1&&i.built.Box.Z1<=x.box.Z2&&i.built.Box.Z2>=x.box.Z1);
  const cuts=x=>{const n=onIt(x).map(i=>i.name);return n.length?el('div','warnbox',`${n.length>2?n.length+' of your builds are':n.join(' and ')+(n.length>1?' are':' is')} here. If ${n.length>1?'they were':'it was'} built after this, remove ${n.length>1?'them':'it'} in Builds first, or parts of ${n.length>1?'them':'it'} will be taken out.`):null};
  const ready=()=>{const s=state();return s&&s.joined&&!W().on};
  function one(x){const g=btn('go','Put it back',()=>go({Do:'restore',ID:x.id},g));g.disabled=!ready();
    sheet(x.name,el('p','',`Every block in that ${x.box.X2-x.box.X1+1} by ${x.box.Z2-x.box.Z1+1} area goes back to how it was ${ago(x.at)}. Anything built there since is taken out. ${undoSay}`),wrong(x),cuts(x),g,ready()?null:el('p','say',W().on?'Brickie is busy just now.':'Join your world first.'),btn('plain','Show it on the Live Map',()=>{shut();box=[x.box.X1,x.box.Z1,x.box.X2,x.box.Z2].map(Number);key='';view(box)}),btn('plain bad','Delete this copy',()=>sheet('Delete '+x.name+'?',el('p','','The copy on your phone goes. Your world stays as it is.'),btn('go danger','Delete it',()=>go({Do:'drop',ID:x.id})),btn('plain','Keep it',shut))))}
  function back(x,rest){const g=btn('go','Undo it',()=>go({Do:'undo',ID:x.id},g)),redo=x.why.startsWith('undoing '),mate=((redo?W().redos:W().undos)||[])[0],late=x.plan&&mate&&mate.id!==x.id;if(redo)g.textContent='Do it again';g.disabled=!ready()||late;sheet(redo?'Redo '+x.why.slice(8)+'?':'Undo '+x.why+'?',el('p','',redo?`Does it again, as it was before you undid it ${ago(x.at)}.`:`Puts back the ${esc(x.n)} blocks that changed ${ago(x.at)}${x.plan?', and your builds list with them':''}. What was inside chests can't be brought back.`),wrong(x),x.plan?null:cuts(x),late?el('p','say','Something was changed after this. Undo that first.'):W().on?el('p','say','Brickie is busy just now.'):ready()?null:el('p','say','Join your world first.'),g,el('div','two',btn('plain','Leave it',shut),...(rest||[])))}
  const undo=()=>{const l=W().undos||[],r=(W().redos||[])[0];if(l.length)back(l[0],[btn('plain','All changes',saved),r?btn('plain','Redo instead',()=>back(r)):null]);else if(r)back(r)};
  const copy=()=>sheetFor('Copy to the Library',(b,v)=>{let bare=v.made;const n=field('Name it, such as Blacksmith'),g=btn('go','Copy it',()=>go({Do:'copy',Name:n.value,Bare:bare},g));
    b.append(el('p','say','It goes in the Library, under My maps. From there you can turn it and place it anywhere, in any world. Signs, beds and potted plants come too. What\'s inside chests doesn\'t.'),n,tick('Leave out the land and trees',bare,x=>bare=x),el('p','say','Takes only what\'s been built. Turn this off to copy everything in the box.'),g)});
  const clear=()=>sheetFor('Clear this area',(b,v)=>{let y=v.ground;const g=btn('go danger','Clear it',()=>go({Do:'clear',Y:y},g));b.append(el('p','','Takes out everything above this height: buildings, trees and hills.'),step('Down to Y',y,n=>y=n),el('p','say',`The ground here is mostly at Y ${v.ground}. ${undoSay}`),...warn(v).filter(Boolean),g)});
  const level=()=>sheetFor('Level the ground',(b,v)=>{let y=v.ground,f=true;const g=btn('go','Level it',()=>go({Do:'flatten',Y:y,Fill:f},g));b.append(el('p','',`Makes the ground flat.${v.made?' Anything built above that height is taken out.':''}`),step('Ground at Y',y,n=>y=n),el('p','say',`It's mostly at Y ${v.ground} now. ${undoSay}`),tick('Fill in dips, holes and water',true,x=>f=x),...warn(v).filter(Boolean),g)});
  const trees=()=>sheetFor('Clear the trees',(b,v)=>{let p=false;const g=btn('go',v.trees?`Take out ${v.trees===1?'1 tree':v.trees+' trees'}`:'Clear them',()=>go({Do:'trees',Plants:p},g)),t=tick('Grass, flowers and mushrooms too',false,x=>{p=x;g.disabled=!v.trees&&!p});g.disabled=!v.trees;b.append(el('p','',v.trees?'Whole trees come out, even where their leaves reach past the box. Buildings made of logs stay.':'There are no trees in here.'),t,el('p','say',undoSay),g)});
  const all=async()=>blocks||(blocks=await fetch('/w/blocks',{headers:hd}).then(r=>r.json()));
  const fill=()=>sheetFor('Fill this area',async(b,v)=>{
    const T=tools(),list=await all(),first=()=>b.replaceChildren(T.chooser(list,'Search blocks',T.line,then,COMMON));
    function then(x){let y1=v.ground+1,y2=v.ground+4,how='all';const n=el('p','say'),say=()=>{const h=Math.abs(y2-y1)+1;n.textContent=`${w()} by ${d()}, ${h===1?'1 block':h+' blocks'} high. The ground is mostly at Y ${v.ground}. ${undoSay}`},g=btn('go','Fill it',()=>go({Do:'fill',Block:x[0],Y1:y1,Y2:y2,How:how},g));say();
      b.replaceChildren(el('div','chosen',T.swatch(x[2]),el('b','',x[1])),T.some([['all','Solid'],['gaps','Only the gaps'],['walls','Walls'],['hollow','Hollow box']],how,z=>how=z),step('From Y',y1,z=>{y1=z;say()}),step('To Y',y2,z=>{y2=z;say()}),n,...warn(v).filter(Boolean),g,btn('plain','Choose another block',first))}
    first()});
  const COMMON={Common:/^(stone|cobblestone|stone_bricks|smooth_stone|dirt|grass_block|sand|gravel|water|lava|glass|oak_planks|spruce_planks|birch_planks|dark_oak_planks|oak_log|spruce_log|brick_block|white_concrete|gray_concrete|black_concrete|white_wool|quartz_block|deepslate_bricks|deepslate_tiles|sandstone|mud_bricks|snow|ice|glowstone|sea_lantern|bookshelf|iron_block|gold_block|diamond_block|obsidian)$/,Stone:/stone|slate|granite|diorite|andesite|tuff|calcite|basalt|brick|quartz|prismarine|purpur|sulfur|cinnabar/,Wood:/planks|_log$|_wood$|bamboo|_stem$|hyphae/,Colour:/concrete|terracotta|wool|stained_glass|clay/,Nature:/dirt|grass|sand|gravel|mud|moss|leaves|snow|ice|podzol|mycelium|ore$|water|lava|nylium|soul|coral_block/,Shapes:/stairs|slab|fence|wall$/};
  const swap=()=>sheetFor('Swap blocks',async(b,v)=>{
    const T=tools(),list=await all(),row=(x,f)=>btn('row1',[T.swatch(x[2]),el('span','',x[1]),el('small','',esc(x[3]))],f),first=()=>b.replaceChildren(el('p','say','Which block do you want to change?'),T.chooser(v.blocks,'Search what\'s here',row,then));
    const then=x=>b.replaceChildren(el('p','say',`Change ${esc(x[3])} ${x[1].toLowerCase()} for what?`),btn('plain','Nothing, just take them out',()=>last(x,['air','Nothing'])),T.chooser(list.filter(y=>y[0]!==x[0]),'Search blocks',T.line,y=>last(x,y),COMMON),btn('plain','Choose another block',first));
    const last=(x,y)=>{const g=btn('go',y[0]==='air'?'Take them out':'Swap them',()=>go({Do:'replace',From:x[0],Block:y[0]},g));b.replaceChildren(el('div','chosen',T.swatch(x[2]),el('b','',x[1])),el('p','',y[0]==='air'?`All ${esc(x[3])} of them come out.`:`All ${esc(x[3])} of them become ${y[1].toLowerCase()}. Stairs and the like keep facing the same way where they can.`),el('p','say',undoSay),...(/chest|barrel|shulker|furnace|hopper/.test(x[0])?warn(v).filter(Boolean):[]),g,btn('plain','Start again',first))};
    first()});
  function exact(){
    const i=box.map((v,n)=>{const e=Object.assign(el('input'),{type:'number',value:v});e.setAttribute('aria-label',['West X','North Z','East X','South Z'][n]);return e});
    sheet('Set the box exactly',el('div','xyz xz',...i.map((e,n)=>el('label','',['X from','Z from','X to','Z to'][n],e))),el('p','say',`Up to ${MAX} by ${MAX} blocks.`),btn('go','Set it',()=>{const v=i.map(e=>Math.trunc(+e.value||0));box=[Math.min(v[0],v[2]),Math.min(v[1],v[3]),Math.max(v[0],v[2]),Math.max(v[1],v[3])];box[2]=Math.min(box[2],box[0]+MAX-1);box[3]=Math.min(box[3],box[1]+MAX-1);shut();key='';calm();view(box)}));
  }
  function bar(){
    const x=W(),u=(x.undos||[])[0],k=J([box,x.did,said,u&&u.id,state()&&state().joined]);if(k===key)return;key=k;const e=$('tb-area');
    const t=(ic,l,f,c,off)=>{const b=btn(c||'',[svg(I[ic]),el('span','',l)],()=>{said=null;f()});b.disabled=!!off;return b},r=said||x.did,out=r?el('p','reply '+(r.bad?'bad':'ok'),el('span','',r.text)):null;
    if(out&&r.entry)out.append(btn('','Place it',()=>{const l=x.library.find(l=>l.id===r.entry);if(l){stop();paint();detail({src:{kind:'lib',id:l.id},name:l.name})}}));
    const name=btn('arname',[Object.assign(el('b','',`${w()} by ${d()}`),{id:'ar-name'}),Object.assign(el('span','',range()),{id:'ar-say'})],exact,'Set the box exactly');
    e.replaceChildren(el('div','tb-head',name,btn('chip','Done',()=>{stop();poll()})),...(out?[out]:[]),el('div','tools',t('keep','Save',save),t('copy','Copy',copy),t('level','Level',level),t('undo','Undo',()=>u&&back(u),'',!u),t('fill','Fill',fill),t('swap','Swap',swap),t('tree','Trees',trees),t('broom','Clear',clear,'bad')));
  }

  // ---- places
  function place(p,after){ // a new one has no id
    const n=field('Name it, such as Home',p.name),save=async()=>{const r=await raw('/w/place',{ID:p.id||'',Name:n.value,X:p.x,Y:p.y,Z:p.z});if(r.error){err.textContent=r.error;err.hidden=false;return}shut();await poll();if(after)after()},err=el('p','reply bad');err.hidden=true;
    sheet(p.id?p.name:'Save this place',el('p','say',`X ${p.x}, Y ${p.y}, Z ${p.z}`),n,err,btn('go',p.id?'Rename it':'Save it',save),p.id?btn('plain bad','Remove this place',async()=>{await raw('/w/place',{Do:'drop',ID:p.id});shut();await poll();if(after)after()}):null);
  }
  return{undo,on,start,stop,draw,pins,placeNear,grab,pull,drop,bar,place,saved,live,key:()=>[box,held&&1,W()&&W().places]};
}
