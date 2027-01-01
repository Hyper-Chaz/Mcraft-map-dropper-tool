// The 3D pictures, and the full-screen view with its layer plans and materials list.
function Look({el,btn,svg,q,hd,copy,esc,I}){
  const $=id=>document.getElementById(id),get=async(p,a)=>{const r=await fetch(p+'?'+q(a),{headers:hd});if(!r.ok)throw Error((await r.text()).trim()||"This part of the picture couldn't be drawn.");return r};
  const cap=s=>s?s[0].toUpperCase()+s.slice(1):s,range=(min,max,value,label)=>{const i=Object.assign(el('input'),{type:'range',min,max,step:1,value});i.setAttribute('aria-label',label);return i};

  // view3d puts a viewer in box. what() tells it about a tapped block; without it, a small tag shows the name.
  function view3d(box,args,o={}){
    const cv=el('canvas'),load=el('div','load','Building the picture'),cut=range(1,100,100,'Hide the upper layers'),bar=el('div','slice',el('span','','Cut away'),cut),tag=el('div','tag');
    cv.setAttribute('role','img');cv.setAttribute('aria-label','3D view. Drag to turn round what you touch, pinch to zoom, two fingers to slide, tap a block to see what it is, double-tap to go closer.');tag.hidden=true;tag.setAttribute('aria-live','polite');
    box.append(cv,load,bar,tag);let v=null,last='',n=0,cur=null,found=null,asked=0;try{v=Viewer(cv)}catch(e){v=null}
    if(!v){load.textContent="This phone can't show the 3D view.";bar.hidden=true}
    cv.onlost=()=>{load.hidden=false;load.textContent='The phone needed its graphics memory back. Close this and open it again.'};
    cut.oninput=()=>{const h=v.size[1];v.slice(cut.value>=100?1e4:Math.max(1,h*cut.value/100))};
    const say=f=>{found=f&&f.hit?f:null;v.mark(found?[f.x,f.y,f.z]:null);if(o.what)o.what(found);else{tag.hidden=!found;if(found)tag.textContent=[found.name,...found.facts].join(', ')}};
    cv.viewer=v;if(v)v.ontap=async r=>{
      const m=++asked,a={...cur,cut:r.cut};['x','y','z'].forEach((k,i)=>{a['r'+k]=r.o[i].toFixed(4);a['d'+k]=r.d[i].toFixed(6)});
      try{const f=await get('/w/pick',a).then(r=>r.json());if(m===asked)say(f)}catch(e){}};
    const api={v,say,get args(){return cur},get scene(){return api.s},async show(a,keep){const k=q(a);if(k===last||!v)return;last=k;const m=++n;asked++;if(!keep){load.hidden=false;load.textContent='Building the picture'}
        try{const s=await get('/w/scene',a).then(r=>r.json());if(m!==n)return;cur=a;api.s=s;found=null;tag.hidden=true;if(o.what)o.what(null);
          s.get=async(x,z,l,c)=>(await get('/w/tile',{...a,x,z,lod:l,cut:c})).arrayBuffer();s.footing=(x,z)=>get('/w/footing',{...a,x,z}).then(r=>r.json());
          s.ready=()=>{if(m!==n)return;load.hidden=true;if(v.whole&&v.empty){load.hidden=false;load.textContent=o.none||"There's nothing here to show."}};s.failed=e=>{if(m===n){load.hidden=false;load.textContent=e.message}};v.open(s,keep);cut.value=100;if(o.scene)o.scene(s)}
        catch(e){if(m===n){last='';load.hidden=false;load.textContent=/fetch/i.test(e.message)?'MapDrop stopped answering. Close the app and open it again.':e.message}}},
      free(){if(api.tools){api.tools.keep();api.tools.free()}n++;asked++;v&&v.free();box.textContent=''}};
    if(o.tools&&v)api.tools=tools(box,v,bar,()=>cur,()=>found);
    if(args)api.show(args);return api;
  }

  // tools are the buttons down the side of the full-screen view: walk about, ready-made views, and back to where you were.
  const spots=new Map(); // the view each thing was last left at, while MapDrop is open
  const keyOf=a=>{const {v,sx,sz,...k}=a||{};return q(k)};
  function tools(box,v,bar,args,found){
    const ic=(n,t,f)=>{const b=el('button','',svg(n),el('span','',t));b.type='button';b.onclick=f;return b};
    const list=el('div','vlist');list.hidden=true;list.setAttribute('role','group');list.setAttribute('aria-label','Views');
    const shutList=()=>{list.hidden=true;views.setAttribute('aria-expanded','false')};
    const walk=ic(I.walk,'Walk',()=>{shutList();if(v.walking)v.leave();else{const f=found();v.enter(f?[f.x,f.y,f.z]:null)}}),views=ic(I.eye,'Views',()=>{list.hidden=!list.hidden;views.setAttribute('aria-expanded',String(!list.hidden));if(!list.hidden)fill()}),back=ic(I.undo,'Back',()=>{shutList();if(!v.back()){const s=spots.get(keyOf(args()));if(s)v.view=s}hint()});
    const side=el('div','vside',walk,views,back),pad=el('div','pad',el('i')),up=ic(I.up,'Up',null),down=ic(I.up,'Down',null),feet=el('div','vfeet',pad,el('div','ud',up,down)),say=el('p','vsay');
    down.className='dn';feet.hidden=true;say.hidden=true;pad.setAttribute('role','img');pad.setAttribute('aria-label','Drag to walk');box.append(side,list,feet,say);
    const fill=()=>{list.textContent='';const o=(t,f)=>{const b=btn('',t,()=>{f();shutList();hint()});list.append(b)},s=spots.get(keyOf(args()));
      o('Everything',()=>v.from('all'));o('From above',()=>v.from('above'));o('From the north',()=>v.from('north'));o('From the east',()=>v.from('east'));o('From the south',()=>v.from('south'));o('From the west',()=>v.from('west'));if(s)o('Where I was last time',()=>{v.remember();v.view=s})};
    const hint=()=>{back.disabled=!v.behind&&!spots.has(keyOf(args()))};hint();
    let t=0;const tell=m=>{say.textContent=m;say.hidden=!m;clearTimeout(t);if(m)t=setTimeout(()=>say.hidden=true,4200)};
    v.onwalk=on=>{feet.hidden=!on;bar.hidden=on;box.classList.toggle('walking',on);walk.querySelector('span').textContent=on?'Stop':'Walk';walk.setAttribute('aria-pressed',String(on));if(!on){knob(0,0);v.steer&&v.steer(0,0)}else if(v.walking&&!v.walking.fly)tell('Push the pad to walk. Drag anywhere else to look round.');hint()};
    const dot=pad.firstChild,knob=(x,y)=>dot.style.transform=`translate(${x}px,${y}px)`;let id=null;
    const push=e=>{const b=pad.getBoundingClientRect(),R=b.width/2,x=e.clientX-b.left-R,y=e.clientY-b.top-R,l=Math.hypot(x,y),k=l>R*.72?R*.72/l:1;knob(x*k,y*k);const d=Math.min(1,l/(R*.72)),n=d<.16?0:d;v.steer(l?x/l*n:0,l?-y/l*n:0)};
    pad.onpointerdown=e=>{e.preventDefault();id=e.pointerId;try{pad.setPointerCapture(id)}catch(x){}push(e)};pad.onpointermove=e=>{if(e.pointerId===id)push(e)};
    pad.onpointerup=pad.onpointercancel=pad.onlostpointercapture=e=>{if(e.pointerId!==id)return;id=null;knob(0,0);v.steer(0,0)};
    for(const [b,n] of[[up,1],[down,-1]]){b.onpointerdown=e=>{e.preventDefault();try{b.setPointerCapture(e.pointerId)}catch(x){}v.rise(n)};b.onpointerup=b.onpointercancel=b.onlostpointercapture=()=>v.rise(0);b.oncontextmenu=e=>e.preventDefault()}
    const keys={ArrowUp:[0,1],KeyW:[0,1],ArrowDown:[0,-1],KeyS:[0,-1],ArrowLeft:[-1,0],KeyA:[-1,0],ArrowRight:[1,0],KeyD:[1,0]},held=new Set(),go=()=>{let x=0,y=0;held.forEach(k=>{x+=keys[k][0];y+=keys[k][1]});const l=Math.hypot(x,y)||1;v.steer(x/l,y/l)};
    const kd=e=>{if(!v.walking||!keys[e.code])return;e.preventDefault();held.add(e.code);go()},ku=e=>{if(held.delete(e.code))go()};addEventListener('keydown',kd);addEventListener('keyup',ku);
    return{hint,shutList,leave(){if(v.walking){v.leave();return true}if(!list.hidden){shutList();return true}return false},keep(){if(args()&&!v.walking)spots.set(keyOf(args()),v.view)},free(){removeEventListener('keydown',kd);removeEventListener('keyup',ku);clearTimeout(t)}};
  }

  // ---- a building plan of one layer, with its coordinates along the edges
  function planView(box,args,s,what){
    const cv=el('canvas'),g=cv.getContext('2d'),L=38,Tp=24,pics=new Map(),wx=s.world?s.world[0]:0,wz=s.world?s.world[2]:0;cv.setAttribute('role','img');cv.style.touchAction='none';box.append(cv);
    let y=0,cam=null,sel=null,dirty=0,gone=false;
    const fit=()=>{const w=cv.clientWidth-L,h=cv.clientHeight-Tp;if(w<20)return;cam={x:s.w/2,z:s.d/2,k:Math.min(40,.94*Math.min(w/s.w,h/s.d))}};
    const X=x=>(x-cam.x)*cam.k+L+(cv.clientWidth-L)/2,Z=z=>(z-cam.z)*cam.k+Tp+(cv.clientHeight-Tp)/2,back=(px,pz)=>[(px-L-(cv.clientWidth-L)/2)/cam.k+cam.x,(pz-Tp-(cv.clientHeight-Tp)/2)/cam.k+cam.z];
    async function pic(n){let p=pics.get(n);if(p)return p;p=get('/w/layer.png',{...args,y:n}).then(async r=>{const b=await createImageBitmap(await r.blob());p.img=b;draw();return b}).catch(()=>{pics.delete(n)});pics.set(n,p);if(pics.size>10)pics.delete(pics.keys().next().value);return p}
    function draw(){if(!dirty)dirty=requestAnimationFrame(()=>{dirty=0;if(!gone)paint()})}
    function paint(){
      const r=devicePixelRatio||1,w=cv.clientWidth,h=cv.clientHeight;if(!w)return;if(cv.width!==(w*r|0)||cv.height!==(h*r|0)){cv.width=w*r|0;cv.height=h*r|0}if(!cam)fit();if(!cam)return;
      g.setTransform(r,0,0,r,0,0);g.fillStyle='#14262c';g.fillRect(0,0,w,h);g.save();g.beginPath();g.rect(L,Tp,w-L,h-Tp);g.clip();
      g.fillStyle='#22404a';g.fillRect(X(0),Z(0),s.w*cam.k,s.d*cam.k);const p=pics.get(y);g.imageSmoothingEnabled=cam.k<2;if(p&&p.img)g.drawImage(p.img,X(0),Z(0),s.w*cam.k,s.d*cam.k);
      const [a0,b0]=back(L,Tp),[a1,b1]=back(w,h),st=[1,2,5,10,20,50,100,200,500].find(n=>n*cam.k>=40)||1000,lines=(n,c)=>{g.strokeStyle=c;g.lineWidth=1;g.beginPath();
        for(let i=Math.max(0,Math.ceil((a0+wx)/n)*n-wx);i<=Math.min(s.w,a1);i+=n){g.moveTo(Math.round(X(i))+.5,Math.max(Tp,Z(0)));g.lineTo(Math.round(X(i))+.5,Math.min(h,Z(s.d)))}
        for(let i=Math.max(0,Math.ceil((b0+wz)/n)*n-wz);i<=Math.min(s.d,b1);i+=n){g.moveTo(Math.max(L,X(0)),Math.round(Z(i))+.5);g.lineTo(Math.min(w,X(s.w)),Math.round(Z(i))+.5)}g.stroke()};
      if(cam.k>=9)lines(1,'rgba(230,240,238,.1)');lines(st,'rgba(230,240,238,.24)');g.strokeStyle='#e6f0ee';g.lineWidth=1.5;g.strokeRect(X(0),Z(0),s.w*cam.k,s.d*cam.k);
      if(sel){const c=Math.max(6,cam.k),cx=X(sel.x)+cam.k/2,cz=Z(sel.z)+cam.k/2;g.strokeStyle='rgba(244,197,83,.55)';g.lineWidth=1;g.beginPath();g.moveTo(cx,Tp);g.lineTo(cx,cz-c/2);g.moveTo(L,cz);g.lineTo(cx-c/2,cz);g.stroke();g.strokeStyle='#f4c553';g.lineWidth=2.5;g.strokeRect(cx-c/2,cz-c/2,c,c)}
      g.restore();g.fillStyle='#14262c';g.fillRect(0,0,w,Tp);g.fillRect(0,0,L,h);g.fillStyle='#a3bbbc';g.font='12px sans-serif-condensed,"Roboto Condensed",sans-serif';g.textBaseline='middle';
      const tx=sel?X(sel.x)+cam.k/2:-99,tz=sel?Z(sel.z)+cam.k/2:-99,off=st>1?0:.5; // a number names a block, so it sits over the block's middle, or over its near edge from afar
      g.textAlign='center';for(let i=Math.max(0,Math.ceil((a0+wx)/st)*st-wx);i<s.w&&X(i)<w-8;i+=st)if(X(i+off)>L+6&&Math.abs(X(i+off)-tx)>24)g.fillText(i+wx,X(i+off),Tp/2);
      g.textAlign='right';for(let i=Math.max(0,Math.ceil((b0+wz)/st)*st-wz);i<s.d&&Z(i)<h-4;i+=st)if(Z(i+off)>Tp+6&&Math.abs(Z(i+off)-tz)>16)g.fillText(i+wz,L-5,Z(i+off));
      if(sel){g.fillStyle='#f4c553';const cx=X(sel.x)+cam.k/2,cz=Z(sel.z)+cam.k/2;g.font='700 12px sans-serif-condensed,"Roboto Condensed",sans-serif';const tab=(t,x,z)=>{const m=g.measureText(t).width+8;g.fillStyle='#f4c553';g.fillRect(x-m/2,z-9,m,18);g.fillStyle='#1d2410';g.textAlign='center';g.fillText(t,x,z)};if(cx>L)tab(sel.x+wx,cx,Tp/2);if(cz>Tp)tab(sel.z+wz,L/2,cz)}
      g.fillStyle='#14262c';g.fillRect(0,0,L,Tp);g.fillStyle='#e6f0ee';g.textAlign='center';g.font='700 12px sans-serif-condensed,"Roboto Condensed",sans-serif';g.fillText('N',L/2+7,Tp/2+1);g.beginPath();g.moveTo(L/2-5,4);g.lineTo(L/2-1,13);g.lineTo(L/2-9,13);g.fill();g.fillRect(L/2-6,12,2,8);
    }
    const ps=new Map();let last=null,far=0;const at=e=>{const b=cv.getBoundingClientRect();return[e.clientX-b.left,e.clientY-b.top]},mid=()=>{const a=[...ps.values()];return a.length>1?[(a[0][0]+a[1][0])/2,(a[0][1]+a[1][1])/2,Math.hypot(a[0][0]-a[1][0],a[0][1]-a[1][1])]:[...a[0],0]};
    const zoom=(k,x,z)=>{const [a,b]=back(x,z);cam.k=Math.max(.15,Math.min(110,cam.k*k));const [c,d]=back(x,z);cam.x+=a-c;cam.z+=b-d;draw()};
    cv.onpointerdown=e=>{try{cv.setPointerCapture(e.pointerId)}catch(x){}ps.set(e.pointerId,at(e));last=mid();far=ps.size>1?99:0};
    cv.onpointermove=e=>{if(!ps.has(e.pointerId)||!cam)return;ps.set(e.pointerId,at(e));const m=mid();far+=Math.hypot(m[0]-last[0],m[1]-last[1]);if(far<7)return;if(m[2]&&last[2])zoom(m[2]/last[2],m[0],m[1]);cam.x=Math.max(0,Math.min(s.w,cam.x-(m[0]-last[0])/cam.k));cam.z=Math.max(0,Math.min(s.d,cam.z-(m[1]-last[1])/cam.k));last=m;draw()};
    cv.onpointerup=cv.onpointercancel=e=>{if(!ps.delete(e.pointerId))return;if(ps.size){last=mid();return}if(far<7&&e.type==='pointerup'&&cam){const [x,z]=back(...at(e)).map(Math.floor);pick(x>=0&&z>=0&&x<s.w&&z<s.d?{x,z}:null)}};
    cv.addEventListener('wheel',e=>{e.preventDefault();zoom(Math.exp(-e.deltaY*.0015),...at(e))},{passive:false});
    let ask=0;async function pick(p){sel=p;draw();const m=++ask;if(!p){what(null);return}try{const f=await get('/w/at',{...args,x:p.x,y,z:p.z}).then(r=>r.json());if(m===ask)what(f)}catch(e){}}
    const ro=new ResizeObserver(draw);ro.observe(cv);
    return{set(n){y=n;pic(n);if(n+1<s.h)pic(n+1);cv.setAttribute('aria-label',`Layer ${n+1} from above, north at the top`);draw();if(sel)pick(sel)},center(f){sel={x:f.x,z:f.z};if(!cam)fit();if(cam&&cam.k<10){cam.k=Math.max(cam.k,Math.min(14,cam.k*3));cam.x=f.x+.5;cam.z=f.z+.5}draw()},pick,free(){gone=true;ro.disconnect();ask++}};
  }

  // ---- the full-screen view
  let now=null;
  function open(args,o={}){
    close();const full=$('full');full.hidden=false;const seg=el('div','seg'),stage=el('div','stage'),panel=el('div','panel'),bar=el('div','fbar',seg,btn('shut','×',close,'Close'));full.append(bar,stage,panel);
    let mode='',v=null,p=null,scene=null,y=null,found=null,mats=null;const me=now={back:()=>!!(v&&v.tools&&v.tools.leave()),free(){if(v)v.free();if(p)p.free();full.textContent=''}};
    const drop=()=>{if(v)v.free();if(p)p.free();v=p=null;stage.textContent='';stage.className='stage';panel.textContent='';panel.hidden=false};
    const height=n=>{const d=n-scene.ground;return d===0?'the ground itself':d>0?`${esc(d)} above the ground`:`${esc(-d)} below the ground`};
    const where=f=>f.world?`X ${f.world[0]}, Y ${f.world[1]}, Z ${f.world[2]} in your world`:`${esc(f.x)} east and ${esc(f.z)} south of its corner, ${height(f.y)}`;
    const card=(f,extra,hint)=>{const b=el('div','found');if(!f){b.append(el('p','say',hint));return b}
      b.append(...[el('h2','',f.hit?f.name:'Nothing here'),f.facts&&f.facts.length?el('p','',cap(f.facts.join(', '))):null,el('p','say',where(f)),extra].filter(Boolean));return b};
    const solid=()=>{drop();stage.classList.add('view');
      const tell=f=>{found=f;panel.textContent='';panel.append(card(f,f&&el('div','acts',o.act&&f.world?o.act(f):null,el('div','two',btn('plain','Go closer',()=>{v.v.go([f.x,f.y,f.z],Math.max(12,Math.min(34,v.v.dist*.5)));v.tools.hint()}),btn('plain','See this layer',()=>{y=f.y;go('layers',f)}))),'Tap a block to see what it is, or double-tap to go there.'))};
      v=view3d(stage,null,{none:o.none,tools:true,what:tell,scene:s=>{scene=s;if(s.start){v.v.turn(.62,.88);v.v.go(s.start,85,true)}if(v.tools)v.tools.hint()}});tell(null);v.show(args)};
    const layers=at=>{drop();stage.classList.add('plan');if(y==null)y=Math.min(scene.h-1,scene.ground+1);
      const big=el('b','big'),sub=el('span','say'),sl=range(0,scene.h-1,y,'Layer'),info=el('div','');
      const tell=f=>{found=f&&f.hit?f:found;info.textContent='';info.append(...[f?el('p','',el('b','',f.hit?f.name:'Nothing here'),f.facts&&f.facts.length?', '+f.facts.join(', '):''):el('p','say','Tap a square to see what goes there.'),f?el('p','say',f.world?`X ${f.world[0]}, Y ${f.world[1]}, Z ${f.world[2]}`:`X ${f.x}, Z ${f.z} from its north-west corner`):null].filter(Boolean))};
      p=planView(stage,args,scene,tell);const set=n=>{y=Math.max(0,Math.min(scene.h-1,n));sl.value=y;big.textContent=scene.world?'Y '+(scene.world[1]+y):`Layer ${y+1} of ${scene.h}`;sub.textContent=cap(height(y));p.set(y)};
      sl.oninput=()=>set(+sl.value);panel.append(el('div','top',big,sub),el('div','lay',btn('','−',()=>set(y-1),'One layer down'),sl,btn('','+',()=>set(y+1),'One layer up')),info);tell(null);if(at){p.center(at);set(y)}else set(y)};
    const list=async()=>{drop();stage.classList.add('scroll');panel.hidden=true;stage.append(el('p','say','Counting the blocks'));
      try{mats=mats||await get('/w/materials',args).then(r=>r.json())}catch(e){if(me===now&&mode==='list')stage.firstChild.textContent=e.message;return}if(me!==now||mode!=='list')return;
      const st=n=>n<64?'':n%64?`${esc(Math.floor(n/64))} × 64 + ${n%64}`:`${esc(n/64)} × 64`,b=stage;b.textContent='';
      const c=btn('plain','Copy the list',()=>{copy((o.title||'Materials')+'\n'+mats.list.map(m=>`${m.count}  ${m.name}`).join('\n'));c.textContent='Copied';setTimeout(()=>c.textContent='Copy the list',1800)});
      b.append(el('p','',`${esc(mats.total)} blocks of ${esc(mats.list.length)} kinds, counted exactly.`),el('p','say','MapDrop places all of these for you. The list is for building by hand.'),c);let g='',box;
      for(const m of mats.list){if(m.group!==g){g=m.group;b.append(el('h2','grp',g));box=el('ul','mats');b.append(box)}const s=el('i');s.style.background=m.color;box.append(el('li','',s,el('span','',m.name),el('b','',esc(m.count)),el('small','',st(m.count))))}};
    const go=(m,at)=>{if(m===mode&&!at)return;if(m!=='solid'&&!scene)return;mode=m;[...seg.children].forEach(b=>b.setAttribute('aria-pressed',String(b.dataset.m===m)));m==='solid'?solid():m==='layers'?layers(at):list()};
    for(const [m,t] of [['solid','3D'],['layers','Layers'],['list','Materials']]){const b=btn('',t,()=>go(m));b.dataset.m=m;seg.append(b)}go('solid');bar.lastChild.focus({preventScroll:true});
  }
  function close(){if(now){const n=now;now=null;n.free()}$('full').hidden=true}
  return{view3d,open,close,back:()=>!!(now&&now.back&&now.back())};
}
