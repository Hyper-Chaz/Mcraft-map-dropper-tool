// The ground view: a cut through a map from the side, with a line to drag to where the ground should be.
window.Ground=({el,btn,q,hd,T})=>{
const SKY=[116,152,163],SOIL=[92,69,49],SOIL2=[84,62,44],GRASS=[111,160,76],HOLE=[13,26,31];
function view(src,{line,down,change}){
  const cv=el('canvas'),lab=el('span','gl'),deep=el('span','gd'),band=el('div','gb',lab),box=el('div','gv',cv,deep,band),say=el('p','say'),wrap=el('div','gap');
  let d=null,pic=null,along='x',at=0,g=line,want=down||0,win=null,pan=0,aim=null,drag=null,dead=false,req=0;
  cv.setAttribute('role','img');cv.setAttribute('aria-label','The map from the side');band.tabIndex=0;band.setAttribute('role','slider');band.setAttribute('aria-label','Ground line');band.setAttribute('aria-orientation','vertical');
  const need=()=>Math.max(2,d?d.needs[g]:2),dn=()=>Math.min(Math.max(2,g),want==='all'?g:want==='top'?2:need());
  const depth=()=>dn()||2;
  const frame=()=>{ // which layers are on show, and how big a block is
    const h=cv.clientHeight,w=cv.clientWidth,below=Math.max(need(),4)+3,up=Math.max(14,below*.8),c=Math.max(2,Math.min(9,h/(below+up),w/Math.min(80,pic?pic.width+8:80)));
    win={c,h,w,lo:g-below-Math.max(0,(h/c-(below+up))*.3),n:pic?pic.width:1};
  };
  const Y=y=>win.h-(y-win.lo)*win.c;
  function draw(){
    if(dead||!d||!cv.clientWidth)return;if(!win||win.w!==cv.clientWidth)frame();
    const r=Math.min(2,devicePixelRatio||1),{c,h,w}=win,x=cv.getContext('2d');
    if(cv.width!==(w*r|0)){cv.width=w*r;cv.height=h*r}
    const cols=Math.ceil(w/c)+2,rows=Math.ceil(h/c)+2,x0=Math.floor((win.n-w/c)/2+pan),y0=Math.floor(win.lo),im=new ImageData(cols,rows),o=im.data,deepest=g-depth();
    for(let j=0;j<rows;j++){const y=y0+rows-1-j;for(let i=0;i<cols;i++){
      const mx=x0+i;let p=null,open=false;
      if(pic&&mx>=0&&mx<pic.width&&y>=0&&y<pic.height){const k=((pic.height-1-y)*pic.width+mx)*4,a=pic.data;if(a[k+3]){if(a[k]===255&&a[k+1]===0&&a[k+2]===254)open=true;else p=[a[k],a[k+1],a[k+2]]}}
      let q0;if(p){q0=y<deepest?p.map((v,n)=>v*.28+SOIL[n]*.62|0):p}else if(y>g)q0=SKY;else if(open&&y>=deepest)q0=HOLE;else q0=y===g?GRASS:(mx+y)&1?SOIL:SOIL2;
      const k=(j*cols+i)*4;o[k]=q0[0];o[k+1]=q0[1];o[k+2]=q0[2];o[k+3]=255}}
    const t=draw.t||(draw.t=document.createElement('canvas'));t.width=cols;t.height=rows;t.getContext('2d').putImageData(im,0,0);
    x.setTransform(r,0,0,r,0,0);x.imageSmoothingEnabled=false;x.drawImage(t,(x0-((win.n-w/c)/2+pan))*c,Y(y0+rows),cols*c,rows*c);
    const ly=Y(g+1);x.fillStyle='rgba(20,38,44,.55)';x.fillRect(0,ly-2.5,w,5);x.fillStyle='#f4c553';x.fillRect(0,ly-1.5,w,3);
    if(depth()>2){const by=Y(deepest);x.setLineDash([5,5]);x.strokeStyle='#e6f0ee';x.lineWidth=1.5;x.beginPath();x.moveTo(0,by);x.lineTo(w,by);x.stroke();x.setLineDash([]);deep.hidden=false;deep.style.top=Math.min(h-26,by+4)+'px';deep.textContent=`${depth()} layers down`}else deep.hidden=true;
    band.style.top=ly-26+'px';lab.textContent='Your ground';
    band.setAttribute('aria-valuemin',0);band.setAttribute('aria-valuemax',d.h-1);band.setAttribute('aria-valuenow',g);band.setAttribute('aria-valuetext',`Layer ${g}, ${depth()} layers built below ground`);
  }
  const words=()=>{if(!d)return;const n=need(),k=[];
    k.push(n>2?(depth()<n?`Things are built ${n} layers down, but only ${depth()} will go in.`:`Goes ${n} layers below ground. Tunnels, cuttings and rooms are dug out for you.`):'Nothing goes deep below ground.');
    if(!d.sure&&g===d.best)k.push("This map isn't level round its edge, so check the line is where its ground should be.");
    say.textContent=k.join(' ');back.hidden=g===d.best;for(const [k2,b] of Object.entries(pick))b.setAttribute('aria-pressed',String((want||'')===k2));opts.hidden=need()<=2};
  const tell=()=>{words();change({line:g+1,down:Math.max(2,depth())})};
  const put=(n,quiet)=>{n=Math.max(0,Math.min(d.h-1,n));if(n===g)return;g=n;draw();if(!quiet){frame();draw();tell()}};
  async function slice(){const n=++req;const i=new Image();i.src='/w/slice.png?'+q({t:T,src:JSON.stringify({kind:src.kind,id:src.id}),along,at});try{await i.decode()}catch(e){return}if(n!==req||dead)return;
    const c=document.createElement('canvas');c.width=i.width;c.height=i.height;const x=c.getContext('2d',{willReadFrequently:true});x.drawImage(i,0,0);pic=x.getImageData(0,0,i.width,i.height);frame();if(aim!=null){const m=Math.max(0,(win.n-win.w/win.c)/2+8);pan=Math.max(-m,Math.min(m,aim-win.n/2));aim=null}draw()}
  const max=()=>along==='x'?src.d0:src.w0;
  const where=Object.assign(el('input'),{type:'range',min:0,step:1});where.setAttribute('aria-label','Where to cut through the map');let wt=0;where.oninput=()=>{at=+where.value;clearTimeout(wt);wt=setTimeout(slice,60)};
  const back=btn('chip',"Use MapDrop's guess",()=>put(d.best)),opts=el('div','seg even');
  const pick={'':btn('','Everything built',()=>{want='';draw();tell()}),all:btn('','Whole map',()=>{want='all';frame();draw();tell()}),top:btn('','Surface only',()=>{want='top';draw();tell()})};opts.append(...Object.values(pick));
  const start=(n,line)=>e=>{if(!d||!win)return;n.setPointerCapture(e.pointerId);drag={line,x:e.clientX,y:e.clientY,p:pan,g}},end=()=>{if(!drag)return;const m=drag.line&&drag.g!==g;drag=null;if(m){frame();draw();tell()}};
  cv.onpointerdown=start(cv,false);band.onpointerdown=start(band,true);cv.onpointerup=cv.onpointercancel=band.onpointerup=band.onpointercancel=end;
  cv.onpointermove=band.onpointermove=e=>{if(!drag)return;if(drag.line)put(Math.round(drag.g+(drag.y-e.clientY)/win.c),1);else{const m=Math.max(0,(win.n-win.w/win.c)/2+8);pan=Math.max(-m,Math.min(m,drag.p-(e.clientX-drag.x)/win.c));draw()}};
  band.onkeydown=e=>{const n={ArrowUp:1,ArrowDown:-1}[e.key];if(n){e.preventDefault();put(g+n)}};
  wrap.append(el('h2','grp','Ground level'),el('p','say','A cut through the map from the side. Drag the yellow line to where your ground should be.'),box,el('label','slide',el('span','','Move the cut'),where),el('div','gt',btn('chip','Line down',()=>put(g-1),'Move the ground line down a layer'),btn('chip','Line up',()=>put(g+1),'Move the ground line up a layer'),btn('chip','Turn the view',()=>{along=along==='x'?'z':'x';at=along==='x'?d.row:d.col;aim=along==='x'?d.col:d.row;where.max=max()-1;where.value=at;slice()}),back),say,opts);
  fetch('/w/deep?'+q({src:JSON.stringify({kind:src.kind,id:src.id,line:line+1})}),{headers:hd}).then(r=>r.ok?r.json():null).then(o=>{if(!o||dead){wrap.hidden=true;return}d=o;if(down)want=down===Math.max(2,d.needs[g])?'':down===g?'all':down===2?'top':'';const busy=need()>2;at=busy?d.row:src.d0>>1;if(busy)aim=d.col;where.max=max()-1;where.value=at;frame();draw();words();slice();change({line:g+1,down:Math.max(2,depth())},1)});
  const ro=new ResizeObserver(()=>{win=null;draw()});ro.observe(cv);
  return{node:wrap,free(){dead=true;ro.disconnect()},need:()=>d?d.needs[g]:0};
}
return{view}};
