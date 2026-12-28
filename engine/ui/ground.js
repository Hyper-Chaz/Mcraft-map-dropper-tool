// How a map sits in the ground. MapDrop sets it, says so in one line, and keeps the picture and its controls out of the way
// until they're wanted.
window.Ground=({el,btn,q,hd,T})=>{
const SKY=[116,152,163],SOIL=[92,69,49],SOIL2=[84,62,44],GRASS=[111,160,76],HOLE=[13,26,31],ROCK=[52,54,58],ROCK2=[38,40,44];
const n1=(n,w)=>`${n} ${n===1?w:w+'s'}`;
function view(src,{line,down,change,world,note}){
  const cv=el('canvas'),lab=el('button','gl'),deep=el('span','gd'),own=el('span','gd gw'),bed=el('span','gd gk'),box=el('div','gv',cv,own,deep,bed,lab),say=el('p','say'),head=el('div','gh'),body=el('div','gap'),wrap=el('div','gap',el('h2','grp','Ground level'),head,note||'',body);
  let d=null,pic=null,ends=[null,null],along='x',at=0,g=line,want=down||0,win=null,pan=0,aim=null,drag=null,dead=false,req=0,open=false;
  lab.type='button';body.hidden=true;cv.setAttribute('role','img');cv.setAttribute('aria-label','The map from the side');lab.setAttribute('role','slider');lab.setAttribute('aria-label','Your ground. Drag up to sink the map, or down to raise it');lab.setAttribute('aria-orientation','vertical');
  const need=()=>Math.max(2,d?d.needs[g]:2),depth=()=>Math.min(Math.max(2,g),want==='all'?g:want==='top'?2:need())||2,off=()=>d?g-d.best:0;
  const frame=()=>{ // which layers are on show, and how big a block is
    const h=cv.clientHeight,w=cv.clientWidth,below=Math.max(Math.min(need(),40),4)+4,up=Math.max(14,below*.8),c=Math.max(2,Math.min(9,h/(below+up),w/Math.min(80,pic?pic.width+24:80)));
    win={c,h,w,lo:g-below-Math.max(0,(h/c-(below+up))*.3),n:pic?pic.width:1};
  };
  const Y=y=>win.h-(y-win.lo)*win.c,smooth=t=>t<=0?0:t>=1?1:t*t*(3-2*t);
  const land=mx=>{ // the player's own ground beside the map, which slopes to meet its edge
    const s=mx<0?0:1,e=ends[s],away=s?mx-win.n+1:-mx;if(e==null||e===g)return g;const f=g-e,wide=Math.min(32,Math.abs(f)*1.7+2);return away>=wide?g:Math.round(e+f*smooth(Math.max(0,away-1)/wide))};
  const tag=(t,y,s)=>{t.hidden=y==null;if(y!=null){t.textContent=s;t.style.top=Math.max(2,Math.min(win.h-26,y))+'px'}};
  function draw(){
    if(dead||!d||!cv.clientWidth)return;if(!win||win.w!==cv.clientWidth)frame();
    const r=Math.min(2,devicePixelRatio||1),{c,h,w}=win,x=cv.getContext('2d'),room=world.flat?world.room:1e9;
    if(cv.width!==(w*r|0)){cv.width=w*r;cv.height=h*r}
    const cols=Math.ceil(w/c)+2,rows=Math.ceil(h/c)+2,x0=Math.floor((win.n-w/c)/2+pan),y0=Math.floor(win.lo),im=new ImageData(cols,rows),o=im.data,deepest=g-depth(),rock=g-room;
    for(let i=0;i<cols;i++){const mx=x0+i,out=mx<0||mx>=win.n,top=out?land(mx):g;for(let j=0;j<rows;j++){const y=y0+rows-1-j;
      let p=null,hole=false;
      if(pic&&!out&&y>=0&&y<pic.height){const k=((pic.height-1-y)*pic.width+mx)*4,a=pic.data;if(a[k+3]){if(a[k]===255&&a[k+1]===0&&a[k+2]===254)hole=true;else p=[a[k],a[k+1],a[k+2]]}}
      const chk=(mx+y)&1,low=y<rock;let q0;if(p)q0=y<deepest||low?p.map((v,n)=>v*.24+(low?(chk?ROCK:ROCK2):SOIL)[n]*.7|0):p;else if(y>top)q0=SKY;else if(hole&&y>=deepest)q0=HOLE;else q0=y===top?GRASS:low?chk?ROCK:ROCK2:chk?SOIL:SOIL2;
      const k=(j*cols+i)*4;o[k]=q0[0];o[k+1]=q0[1];o[k+2]=q0[2];o[k+3]=255}}
    const t=draw.t||(draw.t=document.createElement('canvas'));t.width=cols;t.height=rows;t.getContext('2d').putImageData(im,0,0);
    x.setTransform(r,0,0,r,0,0);x.imageSmoothingEnabled=false;x.drawImage(t,(x0-((win.n-w/c)/2+pan))*c,Y(y0+rows),cols*c,rows*c);
    const dash=(y,col)=>{x.setLineDash([5,5]);x.strokeStyle=col;x.lineWidth=1.5;x.beginPath();x.moveTo(0,y);x.lineTo(w,y);x.stroke();x.setLineDash([])},n=off(),ly=Y(g+1);
    x.fillStyle='rgba(20,38,44,.55)';x.fillRect(0,ly-2.5,w,5);x.fillStyle='#f4c553';x.fillRect(0,ly-1.5,w,3);
    if(n){const y=Y(d.best+1);dash(y,'#b5e08a');tag(own,n>0?y+4:y-26,"The map's own ground")}else tag(own);
    const dy=Y(deepest),by=Y(rock);if(depth()>2){dash(dy,'#e6f0ee');tag(deep,n>0&&Math.abs(dy-Y(d.best+1))<34?dy+30:dy+4,'Lowest layer Brickie builds')}else tag(deep);
    if(world.flat&&by<h-6&&!(depth()>2&&Math.abs(by-dy)<30))tag(bed,Math.max(by+3,ly+28),'Bedrock');else tag(bed);
    lab.style.top=ly-22+'px';lab.textContent=!n?'Your ground':n>0?`Sinks it ${n}`:`Lifts it ${-n}`;lab.className='gl'+(n?' off':'');
    lab.setAttribute('aria-valuemin',0);lab.setAttribute('aria-valuemax',d.h-1);lab.setAttribute('aria-valuenow',g);lab.setAttribute('aria-valuetext',!n?'Where MapDrop set it':n>0?`The map sinks ${n1(n,'block')}`:`The map is lifted ${n1(-n,'block')}`);
  }
  const words=()=>{if(!d)return;const n=off(),k=need(),m=Math.abs(n),show=t=>btn('chip',t,()=>{open=!open;body.hidden=!open;words();if(open){win=null;draw();if(!pic)slice()}});
    const tick=el('i','gt1');tick.setAttribute('aria-hidden','true');
    head.className='gh'+(n?' off':d.sure?'':' ask');
    if(n)head.replaceChildren(el('b','',n>0?`This sinks the map ${n1(m,'block')} into the ground`:`This lifts the map ${n1(m,'block')} above your grass`),el('p','',n>0?(m>4?'Its lower parts will be buried, and your land will slope down to its edges.':'Your land will slope down to its edges.'):'Your land will slope up to meet it, so it sits on a low hill.'),el('div','gt',btn('chip hay','Put it back',()=>put(d.best)),show(open?'Hide':'Change')));
    else if(d.sure)head.replaceChildren(tick,el('b','','Set for you'),el('p','','It sits level with your grass, and your land slopes to meet its edges.'),el('div','gt',show(open?'Hide':'Change')));
    else head.replaceChildren(el('b','','Have a quick look at this one'),el('p','',"This map has hills all round it, so MapDrop can't be certain where its ground is. The yellow line should run along the map's grass."),el('div','gt',show(open?'Looks right':'Check it')));
    say.textContent=k>2?(depth()<k?`Parts of this map go ${k} layers below the ground, but only ${depth()} will be built.`:`${k===need()&&!n?'This map has':'That puts'} parts ${k} layers below the ground${n?'':', such as tunnels or cellars'}. Brickie digs out the space for them.`):'Nothing goes deep below the ground, so there\'s nothing to dig.';
    for(const [k2,b] of Object.entries(pick))b.setAttribute('aria-pressed',String((want||'')===k2));opts.hidden=k<=2};
  const tell=()=>{words();change({line:g+1,down:Math.max(2,depth())})};
  const put=(n,quiet)=>{n=Math.max(0,Math.min(d.h-1,n));if(n===g)return;g=n;draw();if(!quiet){frame();draw();tell()}};
  async function slice(){const n=++req;let b,e;try{const r=await fetch('/w/slice.png?'+q({t:T,src:JSON.stringify({kind:src.kind,id:src.id}),along,at}),{headers:hd});if(!r.ok)return;e=(r.headers.get('X-Ends')||'-,-').split(',').map(v=>v==='-'?null:+v);b=await createImageBitmap(await r.blob())}catch(x){return}if(n!==req||dead)return;
    const c=document.createElement('canvas');c.width=b.width;c.height=b.height;const x=c.getContext('2d',{willReadFrequently:true});x.drawImage(b,0,0);pic=x.getImageData(0,0,b.width,b.height);ends=e;frame();if(aim!=null){pan=lim(aim-win.n/2);aim=null}draw()}
  const lim=p=>{const m=Math.max(0,(win.n-win.w/win.c)/2+34);return Math.max(-m,Math.min(m,p))};
  const max=()=>along==='x'?src.d0:src.w0;
  const where=Object.assign(el('input'),{type:'range',min:0,step:1});where.setAttribute('aria-label','Which slice of the map to look at');let wt=0;where.oninput=()=>{at=+where.value;clearTimeout(wt);wt=setTimeout(slice,60)};
  const opts=el('div','seg even'),pick={'':btn('','Everything built',()=>{want='';draw();tell()}),all:btn('','Whole map',()=>{want='all';frame();draw();tell()}),top:btn('','Surface only',()=>{want='top';draw();tell()})};opts.append(...Object.values(pick));
  // Only the yellow tag moves the line. Anywhere else, a finger scrolls the page or slides the picture sideways.
  const start=(n,line)=>e=>{if(!d||!win)return;n.setPointerCapture(e.pointerId);drag={line,x:e.clientX,y:e.clientY,p:pan,g}},end=()=>{if(!drag)return;const m=drag.line&&drag.g!==g;drag=null;if(m){frame();draw();tell()}};
  cv.onpointerdown=start(cv,false);lab.onpointerdown=start(lab,true);cv.onpointerup=cv.onpointercancel=lab.onpointerup=lab.onpointercancel=end;
  cv.onpointermove=lab.onpointermove=e=>{if(!drag)return;if(drag.line)put(Math.round(drag.g+(drag.y-e.clientY)/win.c),1);else{pan=lim(drag.p-(e.clientX-drag.x)/win.c);draw()}};
  lab.onkeydown=e=>{const n={ArrowUp:1,ArrowDown:-1}[e.key];if(n){e.preventDefault();put(g+n)}};
  body.append(el('p','say','The map from the side, where it meets your world. The yellow line is your grass.'),box,el('div','two gt2',btn('plain','Raise the map',()=>put(g-1),'Raise the map one block'),btn('plain','Sink the map',()=>put(g+1),'Sink the map one block')),say,opts,
    el('details','',el('summary','','Look somewhere else in the map'),el('label','slide',el('span','','Slice'),where),btn('chip','Look from another side',()=>{along=along==='x'?'z':'x';at=along==='x'?d.row:d.col;aim=20;where.max=max()-1;where.value=at;slice()})));
  fetch('/w/deep?'+q({src:JSON.stringify({kind:src.kind,id:src.id,line:line+1})}),{headers:hd}).then(r=>r.ok?r.json():null).then(o=>{if(!o||dead){wrap.hidden=true;return}d=o;if(down)want=down===Math.max(2,d.needs[g])?'':down===g?'all':down===2?'top':'';const busy=need()>2&&!off();at=busy?d.row:src.d0>>1;aim=busy?d.col:20;where.max=max()-1;where.value=at;open=!!off();body.hidden=!open;words();slice();change({line:g+1,down:Math.max(2,depth())},1)});
  const ro=new ResizeObserver(()=>{win=null;draw()});ro.observe(cv);
  return{node:wrap,free(){dead=true;ro.disconnect()},need:()=>d?d.needs[g]:0};
}
return{view}};
