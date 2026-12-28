// The first-launch screens: what MapDrop is, who Brickie is, and the three things a player needs before joining.
window.Intro=({el,btn,svg,T,pick,done})=>{
  const names={xbox:'Xbox',ps5:'PS5',switch:'Switch'},root=document.getElementById('intro'),still=matchMedia('(prefers-reduced-motion:reduce)');
  let chosen='',at=0,track,go,skip,back,bricks,clouds,note,cards,count;
  const pic=(n,cls)=>Object.assign(el('img',cls||''),{src:`/thumb/intro/${n}.webp?t=${T}`,alt:'',draggable:false});
  const page=(art,...words)=>el('section','in-page',el('div','in-art',art),el('div','in-words',...words));
  const tick=(t,s)=>el('li','',svg('M5 12.5l4.6 4.6L19.5 7'),el('span','',el('b','',t),s?el('small','',s):null));
  const cloud=(x,y,k,o)=>{const s=svg('M8 0h12v4h8v4h8v6H0V8h4V4h4z');s.setAttribute('viewBox','0 0 36 14');s.style.cssText=`left:${x}%;top:${y}%;width:${k}px;opacity:${o}`;return s};
  const choose=id=>{chosen=id;[...cards.children].forEach(c=>c.setAttribute('aria-pressed',String(c.dataset.id===id)));
    note.textContent=id==='xbox'||!id?'You can change this later. Tap Join Console on the map.':id==='ps5'?"PS5 support is new and hasn't been tried on a real PS5 yet. Minecraft may ask for PS Plus or a linked Microsoft account.":"Switch support is new and hasn't been tried on a real Switch yet. Minecraft may ask for Nintendo Switch Online or a linked Microsoft account.";paint()};
  function paint(){const n=track.children.length,last=at===n-1;
    [...track.children].forEach((p,i)=>{p.inert=i!==at});[...bricks.children].forEach((b,i)=>b.classList.toggle('laid',i<=at));count.textContent=`Screen ${at+1} of ${n}`;
    back.hidden=!at;go.textContent=last?(chosen?`Find my ${names[chosen]}`:'Pick your console'):at?'Next':'Get started';go.disabled=last&&!chosen;skip.textContent=last?'Look around first':'Skip'}
  const to=i=>track.scrollTo({left:i*track.clientWidth,behavior:still.matches?'auto':'smooth'});
  function close(find){document.body.classList.remove('intro');root.textContent='';done(find)}
  async function leave(find){go.disabled=skip.disabled=true;await pick({Intro:1,...(chosen?{Console:chosen}:{})});close(find)}
  function open(now){
    root.textContent='';at=0;
    track=el('div','in-track',
      page([el('div','in-name','MapDrop'),pic('drop','full')],el('h1','','Build whole worlds on your console'),el('p','',"Castles, towns, landscapes and maps you've downloaded, built in your own Minecraft world while you watch."),el('small','','Not an official Minecraft product. Not approved by or associated with Mojang or Microsoft.')),
      page(pic('brickie'),el('h1','','Brickie does the building'),el('p','','He joins your world like another player and builds whatever you pick.'),el('p','',"When he joins, pause the game and set him to Operator in the player list. He can't build without it, and he needs it every time.")),
      page(pic('wifi'),el('h1','','Use the same Wi-Fi'),el('p','','Your phone and your console need to be on the same home network. The console can be on Wi-Fi or a cable.'),el('p','',"You don't need a Realm or a server.")),
      page(pic('world'),el('h1','','Open your world'),el('p','','Open it on your console, with these set:'),el('ul','in-ticks',tick('Creative mode'),tick('Cheats on'),tick('Visible to LAN players on',"In the world's Multiplayer settings")),el('p','','Making a new one? A Flat world is easiest to build on.')),
      page(pic('done'),el('h1','','What do you play on?'),cards=el('div','pick',Object.entries(names).map(([id,t])=>{const b=btn('',t,()=>choose(id));b.dataset.id=id;return b})),note=el('p','')));
    root.append(el('div','in-sky',clouds=el('div','in-clouds',cloud(6,17,84,.5),cloud(66,8,112,.42),cloud(88,30,72,.5),cloud(128,13,96,.4))),track,
      el('div','in-foot',el('div','in-row',bricks=el('div','in-bricks',[...track.children].map(()=>el('i',''))),count=el('span','in-count')),go=btn('go','',()=>{if(at<track.children.length-1)to(at+1);else leave(true)}),skip=btn('link','',()=>leave(false))),
      back=btn('in-back',svg('M15 5l-7 7 7 7'),()=>to(at-1),'Back'));
    track.onscroll=()=>{const w=track.clientWidth||1,i=Math.round(track.scrollLeft/w);if(!still.matches)clouds.style.transform=`translateX(${-track.scrollLeft*.16}px)`;if(i!==at){at=i;paint()}};
    track.children[0].querySelector('h1').tabIndex=-1;
    document.body.classList.add('intro');choose(now||'')}
  addEventListener('resize',()=>{if(on()&&track)track.scrollLeft=at*track.clientWidth});
  const on=()=>document.body.classList.contains('intro');
  return{on,open,hide:()=>{if(on()){document.body.classList.remove('intro');root.textContent=''}},back:()=>{if(!at)return false;to(at-1);return true}};
};
