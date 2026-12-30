// Backups, news of a newer version, and pictures turned into blocks.
function Extra({el,btn,svg,hd,J,q,T,sheet,shut,I,esc,state,world,poll,fault,cname,detail,choose,opt,wantFile,view3d,redo,ver}){
  const $=id=>document.getElementById(id);
  Object.assign(I,{backup:'M12 3v10M8 9l4 4 4-4M4 14v6h16v-6M8 17h.01',pict:'M4 5h16v14H4zM4 16l5-5 4 4 3-3 4 4M15.500 9.500h.01',news:'M12 3v11M7 9l5 5 5-5M5 20h14'});
  const A=window.Android,raw=(u,b)=>fetch(u,{method:'POST',headers:hd,body:J(b)}).then(r=>r.json()).catch(()=>({error:'MapDrop stopped answering. Close the app and open it again.'})),W=()=>world();
  const when=t=>new Date(t*1000).toLocaleDateString('en-GB',{day:'numeric',month:'long',year:'numeric'}),mb=n=>n<1e6?`${Math.max(1,Math.round(n/1000))} KB`:`${(n/1e6).toFixed(n<1e7?1:0)} MB`,some=(n,a,b)=>`${esc(n)} ${n===1?a:b||a+'s'}`;
  const openWeb=u=>{if(A&&A.open)A.open(u);else open(u,'_blank','noopener')};

  // ---- one file with everything in it
  function backupSheet(){
    const w=W(),b=w.backed,go=btn('go','Make a backup',async()=>{go.disabled=true;go.textContent='Putting it together';const r=await raw('/w/backup',{Do:'make'});go.disabled=false;go.textContent='Make a backup';if(r.error){fault(r.error);return}
      if(A&&A.save)A.save(r.name,r.file);else{const a=el('a');a.href='/w/file?'+q({t:T,name:r.file});a.download=r.name;a.click()}poll()});
    sheet('Backup',el('p','','One file with all your worlds, builds, library maps, saved areas, places and buttons, and what MapDrop keeps to undo things with.'),
      el('p','say',`${b?`Last made on ${when(b)}. `:"You haven't made one yet. "}Save it somewhere off this phone, such as Google Drive. AI keys and sign-ins are never put in it.`),go,
      el('h2','grp','Put a backup back'),el('p','say','Works on this phone or a new one. MapDrop shows you what\'s in the file before anything changes.'),btn('plain','Choose a backup file',()=>wantFile('backup')),
      w.swap&&btn('link','Go back to how it was before the last restore',()=>sheet('Go back?',el('p','','This swaps everything in MapDrop with what was here before you last put a backup back. You can swap again.'),el('div','pair foot',btn('plain','Leave it',shut),btn('go','Swap them',async()=>{const r=await raw('/w/backup',{Do:'back'});if(r.error){fault(r.error);return}shut();redo()})))));
  }
  // restoreSheet shows what a backup holds. Your Minecraft worlds aren't touched by any of this.
  function restoreSheet(i){
    const w=W(),l=[some((i.worlds||[]).length,'world'),some(i.builds,'build'),some(i.library,'library map'),i.saves?some(i.saves,'saved area'):''].filter(Boolean);
    sheet('Put this backup back?',el('div','facts2',el('b','',when(i.at)),el('p','',l.join(', ')),(i.worlds||[]).length?el('p','say',(i.worlds||[]).slice(0,4).join(', ')+((i.worlds||[]).length>4?' and more':'')):null),
      el('div','warnbox',el('p','',`It takes the place of everything in MapDrop now: ${some((w.worlds||[]).length,'world')} and ${some((w.library||[]).length,'library map')}. Your Minecraft worlds stay exactly as they are. You can swap back afterwards.`)),
      el('div','pair foot',btn('plain','Not now',shut),btn('go','Put it back',async e=>{const b=e.currentTarget;b.disabled=true;b.textContent='Opening it';const r=await raw('/w/backup',{Do:'restore'});if(r.error){b.disabled=false;b.textContent='Put it back';fault(r.error);return}shut();await redo();sheet('Your backup is back',el('p','','Everything in it is here now. Check that the right world is picked, under Your worlds, before you build.'),btn('go','Done',shut))})));
  }
  const isBackup=async()=>{const r=await raw('/w/backup',{Do:'look'});if(r.error){fault(r.error);return true}if(!r.is)return false;restoreSheet(r.is);return true};

  // ---- a newer MapDrop
  const browser='Your browser downloads the app. Open the file when it\'s done and tap Update. Your builds and library stay as they are.';
  let handed=null; // the sheet that has just passed an update to the phone's installer
  // back is called when the player comes back to MapDrop. If it's still this version, the update didn't go in.
  const back=why=>{if(handed&&(why||Date.now()-handed.at>1200))handed.manual(why||"The update wasn't installed.")};
  function newsSheet(){
    const n=W().news;if(!n)return;const inside=A&&A.install,bar=el('div','meter',el('i')),say=el('p','say',inside?'MapDrop downloads it here, then your phone asks you to confirm. Your builds and library stay as they are.':browser),
      more=el('div','gap'),go=btn('go',inside?'Update Now':'Download',()=>inside?fetchIt():openWeb(n.apk)),here=()=>go.isConnected,web=()=>btn('link','Download the file instead',()=>openWeb(n.apk)),
      set=(t,b,...k)=>{say.textContent=t;go.hidden=false;go.disabled=!b;go.textContent='Update Now';bar.hidden=!!b;more.replaceChildren(...k)};
    bar.hidden=true;handed=null;
    // manual is the way out when MapDrop can't update itself, whatever the reason: the player downloads the file.
    const manual=why=>{handed=null;if(!here())return;bar.hidden=go.hidden=true;say.textContent='';more.replaceChildren(el('div','warnbox',el('b','','Manual update required'),el('p','',why)),btn('go','Download',()=>openWeb(n.apk)),el('p','say',browser),btn('link','Try Update Now again',fetchIt))};
    async function fetchIt(){
      set('Getting it from GitHub.');let r=await raw('/w/update',{Do:'get'});
      while(r.on&&here()){const k=r.of?Math.min(100,Math.round(100*r.done/r.of)):0;bar.firstChild.style.width=k+'%';if(k)say.textContent=`Downloading, ${k}%`;await new Promise(f=>setTimeout(f,250));r=await raw('/w/update',{Do:'look'})}
      if(!here())return;if(r.wait)return set(r.error,true);if(r.error||!r.file)return manual(r.error||"The download didn't arrive.");
      let a='bad';try{a=A.install(r.file)}catch(e){}
      if(a===''){set('Your phone is asking you to confirm. Tap Update, then Open when it\'s done.',true);handed={at:Date.now(),manual}}
      else if(a==='ask'){set('The update is ready. Your phone needs your OK first, just this once: turn on Allow from this source for MapDrop, then come back.',true);go.hidden=true;more.replaceChildren(btn('go','Open the setting',()=>{go.hidden=false;more.replaceChildren(web());A.allowUpdates(r.file)}),web())}
      else{await raw('/w/update',{Do:'drop'});manual("The file that arrived isn't one your phone can use.")}
    }
    sheet(['MapDrop ',el('b','new',`v${n.version}`),' available'],n.notes&&n.notes.length?el('ul','',n.notes.map(t=>el('li','',t))):null,n.plays?el('p','say',`It plays Minecraft ${n.plays}.`):null,bar,go,say,more,btn('plain','Not now',async()=>{await later();shut()}));
  }
  const upd='MapDrop update available!';
  const newsCard=()=>{const n=W()&&W().news;return n&&!n.later?btn('newsbox',[svg(I.news),el('span','',el('b','',upd),el('small','',(n.notes||[])[0]||'Tap to see what\'s new.')),svg('M9 5l7 7-7 7')],newsSheet):null};
  // strip is the same news in one line, for the Live Map, where the app opens.
  function strip(){
    const n=W().news&&!W().news.later&&!W().on?W().news:null,x=$('w-news'),k=n?n.version:'';if(x.dataset.k===k)return;x.dataset.k=k;x.hidden=!n;
    x.replaceChildren(...n?[btn('nw',[svg(I.news),el('span','',upd),svg('M9 5l7 7-7 7')],newsSheet),btn('nx',svg('M6 6l12 12M18 6L6 18'),later,'Not now')]:[]);
  }
  const later=async()=>{const n=W().news;if(n)await raw('/w/conf',{Later:n.version});await poll()};
  // look asks for news when the app is opened or come back to. The engine leaves it out if it asked a moment ago.
  const look=()=>fetch('/w/news',{method:'POST',headers:hd}).then(r=>r.json()).then(r=>{if(r.news)poll()}).catch(()=>{});
  // updates looks right now, because the player asked.
  async function updates(){
    const out=el('div','gap',el('p','','Checking for an update.'));sheet('Check for updates',out);
    const r=await fetch('/w/news?now=1',{method:'POST',headers:hd}).then(r=>r.json()).catch(()=>({error:"MapDrop couldn't check. See that this phone is online, then try again."}));await poll();if(!out.isConnected)return;
    if(r.error)out.replaceChildren(el('p','',r.error),btn('go','Try again',updates));else if(r.news)newsSheet();else out.replaceChildren(el('p','','No update available. You are running the latest official version of MapDrop.'),btn('go','Done',shut));
  }
  // behind explains a console that has moved to a newer Minecraft than this app plays.
  function behind(h){
    const out=el('div','gap'),say=(...k)=>out.replaceChildren(...k.filter(Boolean)),see=async b=>{if(b){b.disabled=true;b.textContent='Checking'}const r=await fetch('/w/news?now=1',{method:'POST',headers:hd}).then(r=>r.json()).catch(()=>({error:"MapDrop couldn't check."}));await poll();
      if(r.error)say(el('p','say',r.error),btn('plain','Check again',e=>see(e.currentTarget)));
      else if(r.news)say(el('p','',`${upd}${r.news.plays?` It plays Minecraft ${r.news.plays}.`:''}`),btn('go','See the update',newsSheet));
      else say(el('p','',`There isn't a MapDrop for Minecraft ${h.version} yet. It usually follows a few days after Minecraft updates. Your builds are safe until then.`),btn('plain','Check again',e=>see(e.currentTarget)))};
    say(btn('go','See if there\'s a newer MapDrop',e=>see(e.currentTarget)));return el('div','warnbox',el('p','',h.problem),out);
  }

  // ---- a picture's background
  // backdrop looks for one that can be left out: see-through, a checkerboard that's part of the picture, or one plain
  // colour. It gives the picture without it, trimmed to what's left.
  function backdrop(img){
    const k=Math.min(1,1024/Math.max(img.width,img.height)),w=Math.max(1,Math.round(img.width*k)),h=Math.max(1,Math.round(img.height*k)),N=w*h,c=el('canvas');c.width=w;c.height=h;const g=c.getContext('2d',{willReadFrequently:true});g.imageSmoothingQuality='high';g.drawImage(img,0,0,w,h);
    const im=g.getImageData(0,0,w,h),p=im.data;let clear=0,kind='';for(let i=3;i<p.length;i+=4)if(p[i]<128)clear++;
    if(clear>N*.004)kind='clear';else{const d=drop(p,w,h);if(!d)return null;kind=d.kind;for(let i=0;i<N;i++)if(d.out[i])p[i*4+3]=0}
    let x0=w,y0=h,x1=-1,y1=-1,n=0;for(let y=0;y<h;y++)for(let x=0;x<w;x++)if(p[(y*w+x)*4+3]>127){n++;if(x<x0)x0=x;if(x>x1)x1=x;if(y<y0)y0=y;if(y>y1)y1=y}
    if(n<N*.004)return null;g.putImageData(im,0,0);const o=el('canvas');o.width=x1-x0+1;o.height=y1-y0+1;o.getContext('2d').drawImage(c,-x0,-y0);return{kind,img:o};
  }
  // drop finds which pixels are background in a picture with no see-through parts, starting from its edges.
  function drop(p,w,h){
    const N=w*h,rim=[];for(let x=0;x<w;x++)rim.push(x);for(let y=1;y<h;y++)rim.push(y*w+w-1);for(let x=w-2;x>=0;x--)rim.push((h-1)*w+x);for(let y=h-2;y>0;y--)rim.push(y*w);
    const at=i=>[p[i*4],p[i*4+1],p[i*4+2]],far=(a,b)=>Math.hypot(a[0]-b[0],a[1]-b[1],a[2]-b[2]);
    const common=l=>{const m=new Map();for(const i of l){const q=at(i),k=(q[0]>>3)<<10|(q[1]>>3)<<5|q[2]>>3;m.set(k,(m.get(k)||0)+1)}if(!m.size)return null;const k=[...m].sort((a,b)=>b[1]-a[1])[0][0],q=[(k>>10)*8+4,(k>>5&31)*8+4,(k&31)*8+4],t=[0,0,0];let n=0;for(const i of l){const c=at(i);if(far(c,q)<12){n++;for(let j=0;j<3;j++)t[j]+=c[j]}}return n?t.map(v=>v/n):q};
    const A=common(rim);if(!A)return null;const inA=rim.filter(i=>far(at(i),A)<14).length/rim.length,rest=rim.filter(i=>far(at(i),A)>=14),B=common(rest),grey=c=>Math.max(...c)-Math.min(...c)<14;
    let kind='',L=0;
    if(B&&grey(A)&&grey(B)&&far(A,B)>14){ // a checkerboard has two greys that take turns, in steps of one size
      const side=i=>{const c=at(i),a=far(c,A),b=far(c,B);return Math.min(a,b)>Math.max(16,far(A,B)*.45)?0:a<b?1:2},runs=[];let last=0,n=0;for(const i of rim){const s=side(i);if(s===last)n++;else{if(last)runs.push(n);last=s;n=1}}
      const l=runs.filter(n=>n>1).sort((a,b)=>a-b);if(l.length>=8){L=l[l.length>>1];const even=l.filter(n=>Math.abs(n-L)<=Math.max(1.5,L*.3)).length/l.length,two=rim.filter(i=>side(i)===2).length/rim.length,one=rim.filter(i=>side(i)===1).length/rim.length;if(L>3&&even>.55&&one+two>.5&&one>.15&&two>.15)kind='check'}
    }
    if(!kind&&inA>.82)kind='plain';if(!kind)return null;
    const d=kind==='check'?[B[0]-A[0],B[1]-A[1],B[2]-A[2]]:[0,0,0],dd=d[0]*d[0]+d[1]*d[1]+d[2]*d[2],tol=kind==='check'?20:26,like=new Uint8Array(N); // 1 near A, 2 near B, 3 between the two
    for(let i=0;i<N;i++){const r=p[i*4]-A[0],q=p[i*4+1]-A[1],b=p[i*4+2]-A[2],t=dd?Math.max(0,Math.min(1,(r*d[0]+q*d[1]+b*d[2])/dd)):0;if(Math.hypot(r-t*d[0],q-t*d[1],b-t*d[2])<tol)like[i]=t<.3?1:t>.7?2:3}
    if(kind==='check'){ // plain white or grey that belongs to the subject has none of the other colour near it
      const W1=w+1,sum=v=>{const s=new Uint32Array(W1*(h+1));for(let y=0;y<h;y++){let r=0;for(let x=0;x<w;x++){r+=like[y*w+x]===v;s[(y+1)*W1+x+1]=s[y*W1+x+1]+r}}return s},s1=sum(1),s2=sum(2),R=Math.max(2,Math.ceil(L*1.15)),box=(s,x,y)=>{const a=Math.max(0,x-R),b=Math.max(0,y-R),c=Math.min(w,x+R+1),d=Math.min(h,y+R+1);return s[d*W1+c]-s[b*W1+c]-s[d*W1+a]+s[b*W1+a]};
      const keep=[];for(let y=0;y<h;y++)for(let x=0;x<w;x++){const i=y*w+x;if(!like[i])continue;const a=box(s1,x,y),b=box(s2,x,y);if(Math.min(a,b)<(a+b)*.12)keep.push(i)}for(const i of keep)like[i]=0;
    }
    const out=new Uint8Array(N),st=new Int32Array(N);let n=0;const fill=i=>{const c=[];if(!like[i]||out[i])return c;st[n++]=i;out[i]=1;while(n){const j=st[--n],x=j%w;c.push(j);for(const[k,ok]of[[j-1,x>0],[j+1,x<w-1],[j-w,j>=w],[j+w,j<N-w]])if(ok&&like[k]&&!out[k]){out[k]=1;st[n++]=k}}return c};
    let gone=0;for(const i of rim)gone+=fill(i).length;if(gone<N*.03)return null;
    if(kind==='check'){let seen=0,ok=0;for(let y=0;y<h-L;y+=3)for(let x=0;x<w-L;x+=3){const i=y*w+x,v=like[i],a=like[i+L],b=like[i+L*w],c=like[i+L*w+L];if(!out[i]||v===3||!a||!b||!c||a===3||b===3||c===3)continue;seen++;ok+=a!==v&&b!==v&&c===v}if(seen<20||ok<seen*.6)return null} // one step along or down has to change colour, and one of each has to change it back
    if(kind==='check')for(let i=0;i<N;i++)if(like[i]&&!out[i]){const c=fill(i);if(c.length<L*L*3)for(const j of c)out[j]=like[j]=0} // squares showing through a gap in the subject
    const more=[];for(let i=0;i<N;i++)if(!out[i]){const x=i%w;if(x>0&&out[i-1]||x<w-1&&out[i+1]||i>=w&&out[i-w]||i<N-w&&out[i+w])more.push(i)}for(const i of more)out[i]=1; // the thin rim where the two were blended
    return{kind,out};
  }

  // ---- a picture in blocks
  async function picture(blob){
    let whole;try{whole=await createImageBitmap(blob,{imageOrientation:'from-image'})}catch(e){fault("MapDrop can't open that as a picture.\nJPG, PNG and WebP pictures work.");return}
    let cut=null;try{cut=backdrop(whole)}catch(e){}let bare=!!cut&&cut.kind!=='plain',img=bare?cut.img:whole;
    let long=64,lay='wall',pal='all',mix=true,frame=true,n=0,timer=0,name='My picture';const box=el('div','pview'),pv=el('img');pv.alt='Your picture in blocks';box.append(pv);
    const dims=()=>{const k=long/Math.max(img.width,img.height);return[Math.max(4,Math.round(img.width*k)),Math.max(4,Math.round(img.height*k))]};
    const send=what=>{const[w,h]=dims(),c=document.createElement('canvas');let s=img,sw=img.width,sh=img.height; // shrinking in halves keeps thin lines
      while(sw>w*2&&sh>h*2){const d=document.createElement('canvas');d.width=sw=Math.ceil(sw/2);d.height=sh=Math.ceil(sh/2);const g=d.getContext('2d');g.imageSmoothingQuality='high';g.drawImage(s,0,0,sw,sh);s=d}
      c.width=w;c.height=h;const g=c.getContext('2d',{willReadFrequently:true});g.imageSmoothingQuality='high';g.drawImage(s,0,0,w,h);
      return fetch('/w/picture?'+q({do:what,w,h,lay,pal,mix:mix?1:'',frame:frame&&!bare?1:'',name}),{method:'POST',headers:hd,body:g.getImageData(0,0,w,h).data})};
    const look=()=>{clearTimeout(timer);timer=setTimeout(async()=>{const m=++n,r=await send('look').catch(()=>null);if(m!==n||!r||!r.ok)return;const u=URL.createObjectURL(await r.blob());pv.onload=()=>URL.revokeObjectURL(u);pv.src=u;const[w,h]=dims(),f=frame&&!bare?2:0;say.textContent=lay==='wall'?`${w+f} blocks wide and ${h+f} high, one block thick. It faces south.${bare?' Only the part you can see is built.':''}`:`${w+f} by ${h+f} blocks, set into the ground. North is the top.${bare?' The ground shows through the rest.':''}`},60)};
    const seg=(l,v,f)=>{const s=el('div','seg even',l.map(([x,t])=>{const b=btn('',t,()=>{[...s.children].forEach((c,i)=>c.setAttribute('aria-pressed',String(l[i][0]===x)));f(x);look()});b.setAttribute('aria-pressed',String(x===v));return b}));return s};
    const tick=(t,on,f)=>{const i=Object.assign(el('input'),{type:'checkbox',checked:on});i.onchange=()=>{f(i.checked);look()};return el('label','tick',i,t)},say=el('p','say'),nm=Object.assign(el('input','field'),{value:name,maxLength:40});nm.oninput=()=>{name=nm.value.trim()||'My picture'};
    const edge=tick('Put a wooden frame round it',frame,v=>frame=v);edge.hidden=bare;
    const go=btn('go','Save it and choose a spot',async()=>{go.disabled=true;const r=await send('make').then(r=>r.json()).catch(()=>({error:'The picture couldn\'t be made.'}));go.disabled=false;if(r.error){fault(r.error);return}shut();await poll();const e=W().library.find(e=>e.id===r.entry);if(e)detail({src:{kind:'lib',id:e.id},name:e.name,entry:e})});
    sheet('A picture in blocks',box,say,seg([['wall','On a wall'],['floor','On the ground']],lay,v=>lay=v),el('p','say','Blocks along the longer side:'),seg([[32,'32'],[64,'64'],[96,'96'],[128,'128'],[192,'192'],[256,'256']],long,v=>long=v),
      el('p','say','Made from:'),seg([['all','Any block'],['wool','Wool'],['concrete','Concrete'],['survival','Common']],pal,v=>pal=v),tick('Mix blocks for in-between shades',mix,v=>mix=v),cut?tick(cut.kind==='clear'?'Leave out the see-through part':cut.kind==='check'?'Leave out the checkerboard background':'Leave out the plain background',bare,v=>{bare=v;img=v?cut.img:whole;edge.hidden=v}):null,edge,el('label','f','Name',nm),el('div','foot',go));look();
  }
  return{backupSheet,isBackup,newsCard,newsSheet,strip,look,back,updates,behind,picture};
}
