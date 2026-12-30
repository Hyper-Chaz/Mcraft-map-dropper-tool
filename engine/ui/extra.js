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
  function newsSheet(){
    const n=W().news;if(!n)return;sheet('Update available',el('p','vers',el('span','','MapDrop version installed: '),el('b','',ver())),el('p','vers',el('span','','Latest version available: '),el('b','new',n.version)),
      n.notes&&n.notes.length?el('div','',el('h2','grp',"What's new"),el('ul','',n.notes.map(t=>el('li','',t)))):null,
      btn('go','Download update',()=>openWeb(n.apk)),el('p','say','Your browser downloads the app. Open the file when it\'s done and tap Update. Your builds and library stay as they are.'),btn('plain','Not now',async()=>{await later();shut()}));
  }
  const upd=n=>`MapDrop v${n.version} update available`;
  const newsCard=()=>{const n=W()&&W().news;return n&&!n.later?btn('newsbox',[svg(I.news),el('span','',el('b','',upd(n)),el('small','',(n.notes||[])[0]||'Tap to see what\'s new.')),svg('M9 5l7 7-7 7')],newsSheet):null};
  // strip is the same news in one line, for the Live Map, where the app opens.
  function strip(){
    const n=W().news&&!W().news.later&&!W().on?W().news:null,x=$('w-news'),k=n?n.version:'';if(x.dataset.k===k)return;x.dataset.k=k;x.hidden=!n;
    x.replaceChildren(...n?[btn('nw',[svg(I.news),el('span','',upd(n)),svg('M9 5l7 7-7 7')],newsSheet),btn('nx',svg('M6 6l12 12M18 6L6 18'),later,'Not now')]:[]);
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
      else if(r.news)say(el('p','',`${upd(r.news)}${r.news.plays?`. It plays Minecraft ${r.news.plays}`:''}.`),btn('go','See the update',newsSheet));
      else say(el('p','',`There isn't a MapDrop for Minecraft ${h.version} yet. It usually follows a few days after Minecraft updates. Your builds are safe until then.`),btn('plain','Check again',e=>see(e.currentTarget)))};
    say(btn('go','See if there\'s a newer MapDrop',e=>see(e.currentTarget)));return el('div','warnbox',el('p','',h.problem),out);
  }

  // ---- a picture in blocks
  async function picture(blob){
    let img;try{img=await createImageBitmap(blob,{imageOrientation:'from-image'})}catch(e){fault("MapDrop can't open that as a picture.\nJPG, PNG and WebP pictures work.");return}
    let long=64,lay='wall',pal='all',mix=true,frame=true,n=0,timer=0,name='My picture';const box=el('div','pview'),pv=el('img');pv.alt='Your picture in blocks';box.append(pv);
    const dims=()=>{const k=long/Math.max(img.width,img.height);return[Math.max(4,Math.round(img.width*k)),Math.max(4,Math.round(img.height*k))]};
    const send=what=>{const[w,h]=dims(),c=document.createElement('canvas');let s=img,sw=img.width,sh=img.height; // shrinking in halves keeps thin lines
      while(sw>w*2&&sh>h*2){const d=document.createElement('canvas');d.width=sw=Math.ceil(sw/2);d.height=sh=Math.ceil(sh/2);const g=d.getContext('2d');g.imageSmoothingQuality='high';g.drawImage(s,0,0,sw,sh);s=d}
      c.width=w;c.height=h;const g=c.getContext('2d',{willReadFrequently:true});g.imageSmoothingQuality='high';g.drawImage(s,0,0,w,h);
      return fetch('/w/picture?'+q({do:what,w,h,lay,pal,mix:mix?1:'',frame:frame?1:'',name}),{method:'POST',headers:hd,body:g.getImageData(0,0,w,h).data})};
    const look=()=>{clearTimeout(timer);timer=setTimeout(async()=>{const m=++n,r=await send('look').catch(()=>null);if(m!==n||!r||!r.ok)return;const u=URL.createObjectURL(await r.blob());pv.onload=()=>URL.revokeObjectURL(u);pv.src=u;const[w,h]=dims(),f=frame?2:0;say.textContent=lay==='wall'?`${w+f} blocks wide and ${h+f} high, one block thick. It faces south.`:`${w+f} by ${h+f} blocks, set into the ground. North is the top.`},60)};
    const seg=(l,v,f)=>{const s=el('div','seg even',l.map(([x,t])=>{const b=btn('',t,()=>{[...s.children].forEach((c,i)=>c.setAttribute('aria-pressed',String(l[i][0]===x)));f(x);look()});b.setAttribute('aria-pressed',String(x===v));return b}));return s};
    const tick=(t,on,f)=>{const i=Object.assign(el('input'),{type:'checkbox',checked:on});i.onchange=()=>{f(i.checked);look()};return el('label','tick',i,t)},say=el('p','say'),nm=Object.assign(el('input','field'),{value:name,maxLength:40});nm.oninput=()=>{name=nm.value.trim()||'My picture'};
    const go=btn('go','Save it and choose a spot',async()=>{go.disabled=true;const r=await send('make').then(r=>r.json()).catch(()=>({error:'The picture couldn\'t be made.'}));go.disabled=false;if(r.error){fault(r.error);return}shut();await poll();const e=W().library.find(e=>e.id===r.entry);if(e)detail({src:{kind:'lib',id:e.id},name:e.name,entry:e})});
    sheet('A picture in blocks',box,say,seg([['wall','On a wall'],['floor','On the ground']],lay,v=>lay=v),el('p','say','Blocks along the longer side:'),seg([[32,'32'],[64,'64'],[96,'96'],[128,'128'],[192,'192'],[256,'256']],long,v=>long=v),
      el('p','say','Made from:'),seg([['all','Any block'],['wool','Wool'],['concrete','Concrete'],['survival','Common']],pal,v=>pal=v),tick('Mix blocks for in-between shades',mix,v=>mix=v),tick('Put a wooden frame round it',frame,v=>frame=v),el('label','f','Name',nm),el('div','foot',go));look();
  }
  return{backupSheet,isBackup,newsCard,newsSheet,strip,look,updates,behind,picture};
}
