// The Players tab. One half is the players: what they look like, wear, hold and carry, and things to do for them. The
// other is the world: time, weather, rules, mobs, your own buttons, and any command typed by hand. Everything to choose
// from comes from the live game.
function Commands({el,btn,svg,hd,J,sheet,shut,copy,cname,state,join,I,place,show,pic,goPlayer,openTab,world,setMe,flash}){
  Object.assign(I,{brick:'M3 6h18v5H3zM3 11h8v6H3zM11 11h10v6H11zM10 6v5M16 6v5',cow:'M6 8l-3-2v3l3 2v6h3v4h6v-4h3v-6l3-2V6l-3 2zM9 12h.01M15 12h.01M10 16h4',cmd:'M4 5h16v14H4zM7 9l3 3-3 3M12 15h5',give:'M4 10h16v10H4zM3 6h18v4H3zM12 6v14M12 6C8 6 7 2 9.500 2S12 6 12 6zM12 6c4 0 5-4 2.500-4S12 6 12 6z',fx:'M10 3h4M11 3v6l-5 9a2 2 0 0 0 2 3h8a2 2 0 0 0 2-3l-5-9V3M8 15h8',ench:'M11 4l2 5.500 5.500 2-5.500 2L11 19l-2-5.500-5.500-2 5.500-2zM19 16v4M17 18h4',
    mode:'M7 7h10a4 4 0 0 1 4 4v3a3 3 0 0 1-5.500 1.500h-7A3 3 0 0 1 3 14v-3a4 4 0 0 1 4-4zM8 9.500v3M6.500 11h3M16 11h.01',heart:'M12 20s-7.500-4.500-7.500-10A4 4 0 0 1 12 7.500 4 4 0 0 1 19.500 10c0 5.500-7.500 10-7.500 10z',up:'M12 20V5M6 11l6-6 6 6',msg:'M4 5h16v11H10l-4 4v-4H4z',home:'M4 11l8-7 8 7v9H4zM10 20v-5h4v5',
    empty:'M7 8h10l1 12H6zM9 8V6a3 3 0 0 1 6 0v2M10 12l4 4M14 12l-4 4',skull:'M12 3a8 8 0 0 0-5 14v3h10v-3a8 8 0 0 0-5-14zM9 11.500h.01M15 11.500h.01M10.500 20v-2.500M13.500 20v-2.500',sun:'M12 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM12 2v3M12 19v3M2 12h3M19 12h3M5 5l2 2M17 17l2 2M5 19l2-2M17 7l2-2',cloud:'M7 18h10a4 4 0 0 0 .5-8A6 6 0 0 0 6 9.500 4.300 4.300 0 0 0 7 18z',
    shield:'M12 3l8 3v6c0 5-3.500 8-8 9-4.500-1-8-4-8-9V6z',egg:'M12 3c4 0 6.500 6 6.500 10a6.500 6.500 0 0 1-13 0C5.500 9 8 3 12 3zM9 12h.01M13 9h.01M14 15h.01',find:'M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14zM16 16l5 5',star:'M12 4l2.500 5 5.500.800-4 3.900.900 5.500-4.900-2.600-4.900 2.600.900-5.500-4-3.900 5.500-.8z'});
  const $=id=>document.getElementById(id),get=u=>fetch(u,{headers:hd}).then(r=>r.json()),raw=(u,b)=>fetch(u,{method:'POST',headers:hd,body:J(b)}).then(r=>r.json());
  let L=null,V=null,P=null,pane='folk',one='',view='about',person=null,personKey='',cellAt='',picks={},pickFor='',oneKey='',folkKey='',picked=null,mob=null,key='',recKey='',butKey='',built=false,wait=0,changing=false;
  const list=l=>l.length<2?l.join(''):l.slice(0,-1).join(', ')+' and '+l.at(-1),q=n=>'"'+n.replace(/"/g,'')+'"',cap=s=>s[0].toUpperCase()+s.slice(1);

  // ---- who
  // picked is a list of player names, or 'all'. mob is a kind of mob, or one of them, and takes over when it's set.
  const players=()=>V&&V.players||[],isP=()=>!mob;
  function aims(){
    if(mob){if(!mob.id)return[{sel:`@e[type=${mob.type}]`,name:mob.label}];
      const k=(V.kinds||[]).find(k=>k.type===mob.type),o=k&&k.list.find(o=>o.id===mob.id);if(o)mob.sel=o.sel;return[{sel:mob.sel,name:mob.label}]}
    if(picked==='all')return[{sel:`@a[name=!${q(V.me)}]`,name:'everyone'}];
    return(picked||[]).filter(n=>players().some(p=>p.name===n)).map(n=>({sel:q(n),name:n}));
  }
  const who=()=>list(aims().map(a=>a.name));
  // forEach sets who the next thing is for, then does it.
  const forWho=(p,f)=>()=>{mob=null;picked=p;f()};
  // me is which of the players is the person holding the phone: the one they've said, or the host if there's only one.
  const me=()=>{const l=P||[],m=world()&&world().me;return l.some(p=>p.name===m)?m:(l.filter(p=>p.host).length===1?l.find(p=>p.host).name:'')};
  function withMe(f){const m=me();if(m)return f(m);const l=(P||[]).map(p=>p.name);if(l.length===1)return f(l[0]);if(!l.length)return tell('bad',"MapDrop can't see any players yet.");
    sheet('Which one is you?',el('p','say','MapDrop remembers this, so it only asks once.'),el('div','gap',l.map(n=>btn('host face',[faceOf(n),el('b','',n)],async()=>{shut();await setMe(n);f(n)}))))}
  function askWho(t,f){const l=(P||[]).map(p=>p.name);if(!l.length){tell('bad',"MapDrop can't see any players yet.");return}mob=null;if(l.length===1){picked=[l[0]];f();return}
    sheet(t,el('div','gap',l.map(n=>btn('host face',[faceOf(n),el('b','',n)],()=>{shut();picked=[n];f()})),btn('host',[el('b','','Everyone')],()=>{shut();picked='all';f()})))}
  function mobs(){
    const b=sheet('Mobs and items',el('div','gap'),),body=b.lastChild;let open='',k0='';
    const draw=()=>{const ks=V.kinds||[],k=J([open,ks.map(k=>[k.type,k.n]),open&&(ks.find(k=>k.type===open)||{list:[]}).list.map(o=>o.id)]);if(k===k0)return;k0=k;
      const choose=m=>{mob=m;key='';shut();mobTools()},out=[el('p','say',ks.length?`What Brickie can see from where he's standing.`:'Brickie can\'t see any mobs from where he\'s standing. Bring him to you from the Live Map, then look again.')];
      for(const k of ks){const many=k.type==='item'?'All dropped items':`Every ${k.name.toLowerCase()}`;
        out.push(btn('bld menu',[svg(I[k.type==='item'?'empty':'egg']),el('span','',el('b','',k.name),el('small','',k.n+' nearby')),svg(open===k.type?'M7 14l5-5 5 5':'M7 10l5 5 5-5')],()=>{open=open===k.type?'':k.type;draw()}));
        if(open===k.type)out.push(el('div','subs',btn('host',[el('b','',many),el('small','','All of them that the game has loaded, not only those nearby')],()=>choose({type:k.type,label:k.type==='item'?'all dropped items':many.toLowerCase()})),
          k.type==='item'?null:k.list.map(o=>btn('host',[el('b','',o.name||k.name),el('small','',`${o.away>2000?'At':(o.away===1?'1 block':o.away+' blocks')+' from Brickie, at'} ${o.pos.join(', ')}`)],()=>choose({type:k.type,id:o.id,sel:o.sel,label:o.name||'that '+k.name.toLowerCase()})))))}
      body.replaceChildren(...out)};
    draw();const i=setInterval(draw,700);sheet.onshut(()=>clearInterval(i));
  }

  // ---- sending
  function tell(kind,text,out,lines){const e=out||$('c-say');e.className='reply '+kind;e.replaceChildren(el('span','',text));if(lines)e.append(btn('','Make a button',()=>button({name:'',lines})));e.hidden=false;if(!out){clearTimeout(wait);wait=setTimeout(()=>{$('c-say').hidden=true},kind==='ok'?5000:12000)}}
  async function send(lines,good,o={}){
    const b=o.b,out=o.out;if(b)b.disabled=true;let r;
    try{r=await raw('/w/cmd',{Lines:lines,Typed:!!o.typed})}catch(e){r={error:'MapDrop stopped answering. Close the app and open it again.'}}
    if(b)b.disabled=false;const s=r.said||[],bad=s.filter(x=>x.state==='bad'),odd=s.find(x=>x.state==='odd');
    if(r.error)tell('bad',r.error.split('\n')[0],out);
    else if(bad.length)tell('bad',s.length>1&&bad.length<s.length?`${s.length-bad.length} of ${s.length} worked. ${bad[0].text}`:bad[0].text,out);
    else if(odd)tell('odd',odd.text,out);
    else tell('ok',good||s.map(x=>x.text).join(' '),out,o.quiet?null:stencil(lines));
    tick(1);return!r.error&&!bad.length;
  }
  // stencil swaps whoever was picked for {who}, so a command can be used again for someone else.
  const stencil=l=>[...new Set(l.map(c=>aims().reduce((c,a)=>c.split(a.sel).join('{who}'),c)))];
  const risky=c=>/^\/?(kill|clear|kick|deop|stop)\b/i.test(c)||/@e(\s|$)/.test(c)&&!/^\/?(testfor|tag)\b/i.test(c);
  function press(b){const run=()=>send(b.lines.flatMap(c=>c.includes('{who}')?aims().map(a=>c.split('{who}').join(a.sel)):[c]),b.name+' is done.',{quiet:1});if(b.lines.some(c=>c.includes('{who}'))){askWho(b.name+' for who?',go);return}go();function go(){if(b.lines.some(risky))sure(b.name+'?','This button has a command that can\'t be undone.','Do it',run);else run()}}
  function button(b){
    const n=Object.assign(el('input','field'),{placeholder:'Name it, such as Movie night',maxLength:40,value:b.name}),t=Object.assign(el('textarea','mono'),{value:b.lines.join('\n'),placeholder:'/time set day\n/weather clear',spellcheck:false,autocapitalize:'off'}),err=el('p','reply bad');n.setAttribute('aria-label','Name');t.setAttribute('aria-label','Commands');err.hidden=true;
    const put=async o=>{const r=await raw('/w/button',o);if(r.error){err.textContent=r.error;err.hidden=false;return}shut();butKey='';tick()};
    sheet(b.id?'Change this button':'A new button',n,t,el('p','say',"One command on each line. {who} asks which player it's for when you tap it."),err,btn('go','Save it',()=>put({ID:b.id||'',Name:n.value,Lines:t.value.split('\n')})),b.id?btn('plain bad','Remove this button',()=>put({Do:'drop',ID:b.id})):null);
  }
  function buttons(){
    const l=V.buttons||[],k=J([l,changing]);if(k===butKey)return;butKey=k;if(!l.length)changing=false;
    $('c-btns').replaceChildren(...l.map(b=>{const x=btn(changing?'edit':'',changing?[svg(I.edit),el('span','',b.name)]:b.name,()=>changing?button(b):press(b));return x}),btn('add',[svg(I.plus),el('span','',l.length?'Add':'Add a button')],()=>button({name:'',lines:[]})));
    $('c-edit').hidden=!l.length;$('c-edit').textContent=changing?'Done':'Change';
  }
  const reply=()=>{const e=el('p','reply');e.hidden=true;e.setAttribute('role','status');return e};
  // sure asks first, for anything that can't be taken back.
  function sure(title,text,yes,f){sheet(title,el('p','',text),btn('go danger',yes,()=>{shut();f()}),btn('plain','Leave it',shut))}
  const need=()=>{if(aims().length)return true;tell('bad','Pick who it\'s for first.');return false};

  // ---- pieces of a sheet
  // some is a row of choices, one of them pressed.
  function some(opts,v,f){const d=el('div','picks');const set=x=>{v=x;[...d.children].forEach((b,i)=>b.setAttribute('aria-pressed',String(opts[i][0]===x)))};for(const[x,t]of opts)d.append(btn('',t,()=>{set(x);f(x)}));set(v);return d}
  const num=(v,lo,hi,label)=>{const i=Object.assign(el('input','field'),{type:'number',inputMode:'numeric',value:v});i.setAttribute('aria-label',label);i.get=()=>Math.max(lo,Math.min(hi,Math.trunc(+i.value||0)));return i};
  // chooser is a list to search. row draws one choice.
  function chooser(all,ph,row,f,groups){
    const i=Object.assign(el('input','field'),{type:'search',placeholder:ph,autocomplete:'off',spellcheck:false}),d=el('div','rows'),box=el('div','gap',i);let g='';i.setAttribute('aria-label',ph);
    const draw=()=>{const t=i.value.trim().toLowerCase().split(/\s+/).filter(Boolean),m=all.filter(x=>(!g||t.length&&g===Object.keys(groups)[0]||groups[g].test(x[0]))&&t.every(w=>x[1].toLowerCase().includes(w)||x[0].includes(w)));
      if(t.length)m.sort((a,b)=>(b[1].toLowerCase().startsWith(t[0])-a[1].toLowerCase().startsWith(t[0])));
      d.replaceChildren(...m.slice(0,60).map(x=>row(x,()=>f(x))),...(m.length>60?[el('p','say',`${m.length-60} more. Type part of the name to narrow it down.`)]:m.length?[]:[el('p','say','Nothing matches that.')]))};
    if(groups){const s=el('div','seg');const ks=Object.keys(groups);g=ks[0];for(const k of[...ks,'All'])s.append(btn('',k,e=>{g=k==='All'?'':k;[...s.children].forEach(b=>b.setAttribute('aria-pressed',String(b===e.currentTarget)));draw()}));s.children[0].setAttribute('aria-pressed','true');box.append(s)}
    i.oninput=draw;box.append(d);draw();return box;
  }
  const line=(x,f)=>btn('row1',[typeof x[2]==='string'?icon(x[0]):null,el('span','',x[1])].filter(Boolean),f),mobLine=(x,f)=>btn('row1',[icon(x[0]+'_spawn_egg'),el('span','',x[1])],f);
  const swatch=c=>{const i=el('i',c[0]==='~'?'dot':'');i.style.background='#'+c.slice(1);return i};
  const GROUPS={Tools:/_(pickaxe|axe|shovel|hoe)$|shears|fishing_rod|flint_and_steel|bucket|compass|clock|spyglass|^brush$|lead$|name_tag|saddle|elytra|boat|minecart|^map$|empty_map|firework_rocket/,Weapons:/_sword$|_spear$|^bow$|crossbow|trident|^mace$|arrow$|shield|wind_charge|totem|tnt$|end_crystal/,Armour:/_(helmet|chestplate|leggings|boots)$|elytra|horse_armor|wolf_armor|turtle_shell/,
    Food:/^(cooked_|baked_)|apple|bread|carrot|cookie|melon_slice|^(beef|porkchop|mutton|chicken|rabbit|cod|salmon|potato|beetroot|cake|dried_kelp|honey_bottle|sweet_berries|glow_berries)$|stew|soup|pumpkin_pie/,Potions:/potion|ominous_bottle|experience_bottle/,Redstone:/redstone|repeater|comparator|piston|observer|hopper|dispenser|dropper|lever|button$|pressure_plate|rail$|tripwire|daylight|target$|sculk_sensor|crafter|noteblock/,Eggs:/_spawn_egg$/};

  // ---- things to do to whoever's picked
  const each=f=>aims().flatMap(f);
  function give(){
    const out=reply(),b=sheet('Give to '+who(),el('div','gap')),body=b.lastChild;
    let kits=false;const top=()=>some([[false,'One item'],[true,'Kits']],kits,v=>{kits=v;first()}),first=()=>body.replaceChildren(top(),kits?el('div','gap',L.kits.map(k=>btn('host',[el('b','',k.name),el('small','',k.about)],()=>kit(k)))):chooser(L.items,'Search items',line,then,{Popular:{test:x=>L.usual.includes(x)},...GROUPS}));
    function kit(k){out.hidden=true;const it=k.items.map(x=>{const[n,c]=x.split(' ');return[n,+c||1,(L.items.find(i=>i[0]===n)||[n,cap(n.replace(/_/g,' '))])[1]]}),go=btn('go','Give the '+k.name.toLowerCase()+(/set$/.test(k.name)?'':' kit'),()=>send(each(a=>it.map(([n,c])=>`/give ${a.sel} ${n} ${c}`)),`Gave ${who()} the ${k.name.toLowerCase()}${/set$/.test(k.name)?'':' kit'}.`,{b:go,out}));
      body.replaceChildren(el('div','chosen',el('b','',k.name)),el('p','say',it.map(([,c,t])=>c>1?`${c} × ${t}`:t).join(', ')+'.'),go,out,btn('plain','Choose something else',first))}
    function then(x){let n=1;const box=num(1,1,32767,'How many'),go=btn('go','',()=>send(each(a=>`/give ${a.sel} ${x[0]} ${n}`),`Gave ${who()} ${n} × ${x[1]}.`,{b:go,out})),say=()=>{go.textContent=`Give ${n} × ${x[1]}`};
      const row=some([[1,'1'],[16,'16'],[64,'64'],[320,'5 stacks']],1,v=>{n=v;box.value=v;say()});box.oninput=()=>{n=box.get();[...row.children].forEach(b=>b.setAttribute('aria-pressed','false'));say()};say();out.hidden=true;
      body.replaceChildren(el('div','chosen',icon(x[0]),el('b','',x[1])),el('label','f','How many',row),box,go,out,btn('plain','Choose something else',first))}
    first();
  }
  function teleport(){
    const out=reply(),me=aims(),go=(t,name)=>e=>send(each(a=>`/tp ${a.sel} ${t}`),`${cap(who())} went to ${name}.`,{b:e.currentTarget,out}),X=num(0,-3e7,3e7,'X'),Y=num(0,-64,319,'Y'),Z=num(0,-3e7,3e7,'Z');
    const at=(players().find(p=>p.pos&&me.some(m=>m.name===p.name))||{pos:V.at}).pos;[X.value,Y.value,Z.value]=at;
    const to=players().filter(p=>!(me.length===1&&me[0].name===p.name));
    sheet('Teleport '+who(),el('div','gap',to.map(p=>btn('host',[el('b','','To '+p.name),p.pos?el('small','',p.pos.join(', ')):''],go(q(p.name),p.name))),btn('host',[el('b','','To Brickie'),el('small','',V.at.join(', '))],go(q(V.me),'Brickie')),(V.places||[]).map(p=>btn('host',[el('b','','To '+p.name),el('small','',[p.x,p.y,p.z].join(', '))],go(spotOf(p),p.name))),
      el('div','xyz',...[['X',X],['Y',Y],['Z',Z]].map(([l,i])=>{i.className='';return el('label','',l,i)})),btn('go','Go to these coordinates',e=>send(each(a=>`/tp ${a.sel} ${X.get()} ${Y.get()} ${Z.get()}`),`${cap(who())} went to ${X.get()}, ${Y.get()}, ${Z.get()}.`,{b:e.currentTarget,out})),out));
  }
  const secs=[['30','30 seconds'],['300','5 minutes'],['infinite','Until cleared']],lv=n=>['1','2','3','4','5','10'].slice(0,n).map(x=>[+x,x]);
  function effects(){
    const out=reply(),b=sheet('Effects for '+who(),el('div','gap')),body=b.lastChild;
    const first=()=>body.replaceChildren(btn('plain','Clear all their effects',e=>send(each(a=>`/effect ${a.sel} clear`),'Cleared.',{b:e.currentTarget,out})),out,chooser(L.effects,'Search effects',line,then));
    function then(x){let t='30',n=1,hide=true;const now=/^(instant_|saturation)/.test(x[0]),tick=Object.assign(el('input'),{type:'checkbox',checked:true});tick.onchange=()=>hide=tick.checked;out.hidden=true;
      const go=btn('go','Give '+x[1].toLowerCase(),()=>send(each(a=>`/effect ${a.sel} ${x[0]} ${now?1:t} ${n-1} ${hide}`),`Gave ${who()} ${x[1].toLowerCase()} ${n}.`,{b:go,out}));
      body.replaceChildren(el('div','chosen',el('b','',x[1])),now?'':el('label','f','How long',some(secs,t,v=>t=v)),el('label','f','Level',some(lv(6),1,v=>n=v)),el('label','tick',tick,'Hide the bubbles'),go,out,btn('plain','Choose another',first))}
    first();
  }
  function enchant(){
    const out=reply(),b=sheet('Enchant for '+who(),el('div','gap')),body=b.lastChild;
    const first=()=>body.replaceChildren(el('p','say','It goes on whatever they\'re holding.'),chooser(L.enchants,'Search enchantments',(x,f)=>line([x[0],x[1]],f),then));
    function then(x){let n=x[2];out.hidden=true;const go=btn('go','Add '+x[1].toLowerCase(),()=>send(each(a=>`/enchant ${a.sel} ${x[0]} ${n}`),`Added ${x[1].toLowerCase()} ${n}.`,{b:go,out}));
      body.replaceChildren(el('div','chosen',el('b','',x[1])),x[2]>1?el('label','f','Level',some(lv(x[2]),n,v=>n=v)):'',go,out,btn('plain','Choose another',first))}
    first();
  }
  function mode(){const out=reply();sheet('Game mode for '+who(),el('div','two',[['survival','Survival'],['creative','Creative'],['adventure','Adventure'],['spectator','Spectator']].map(([m,t])=>btn('plain tall',t,e=>send(each(a=>`/gamemode ${m} ${a.sel}`),`${cap(who())} ${aims().length>1?'are':'is'} in ${t}.`,{b:e.currentTarget,out})))),out)}
  function levels(){const out=reply(),i=num(5,1,1000,'Levels'),f=s=>e=>send(each(a=>`/xp ${s}${i.get()}L ${a.sel}`),`${s?'Took':'Gave'} ${i.get()} ${i.get()===1?'level':'levels'}.`,{b:e.currentTarget,out});
    sheet('Levels for '+who(),some([[1,'1'],[5,'5'],[10,'10'],[30,'30']],5,v=>i.value=v),i,btn('go','Give levels',f('')),btn('plain','Take levels',f('-')),out)}
  function message(){
    let how='tell';const out=reply(),t=Object.assign(el('textarea'),{placeholder:'Dinner\'s ready',maxLength:200}),go=btn('go','Send it',()=>{const m=t.value.replace(/\s+/g,' ').trim();if(!m){t.focus();return}send(each(a=>how==='tell'?`/tell ${a.sel} ${m}`:`/title ${a.sel} ${how} ${m}`),'Sent.',{b:go,out})});t.setAttribute('aria-label','Your message');
    sheet('Message '+who(),t,some([['tell','In the chat'],['title','Big, on screen'],['actionbar','Small, on screen']],how,v=>how=v),go,out)}
  const heal=()=>send(each(a=>[`/effect ${a.sel} instant_health 1 20 true`,`/effect ${a.sel} saturation 1 20 true`]),`${cap(who())} ${aims().length>1?'are':'is'} healed and fed.`);
  const spawn=()=>send(each(a=>`/execute as ${a.sel} at @s run spawnpoint @s ~ ~ ~`),`${cap(who())} will come back here after dying.`);
  const empty=()=>sure(`Clear ${who()}'s items?`,'Everything they\'re carrying and wearing is gone for good. There\'s no way to undo it.','Clear their items',()=>send(each(a=>`/clear ${a.sel}`),'Cleared.'));
  const kill=()=>mob?sure(`Remove ${who()}?`,mob.type==='item'?'Every item lying on the ground, anywhere the game has loaded, is gone for good.':mob.id?'It can\'t be brought back, and it may drop its loot.':'This covers every one the game has loaded, not only those near Brickie. That includes pets and any with names.','Remove '+(mob.id?'it':'them'),()=>{const n=who();send(each(a=>`/kill ${a.sel}`),`Removed ${n}.`);mob=null})
    :sure(`Kill ${who()}?`,'They die where they stand. Unless Keep items when you die is on, they drop what they\'re carrying.','Kill',()=>send(each(a=>`/kill ${a.sel}`),`Killed ${who()}.`));
  // actions is the grid of things to do to whoever's picked.
  function actions(set,full){
    const t=(ic,l,f,c,tone)=>{const b=btn(c||'',[svg(I[ic]),el('span','',l)],()=>{set();if(L&&need())f()});if(tone)b.style.setProperty('--i',tone);return b};
    return el('div','tools hue',...(full?[t('give','Give',give,'','#ffc94d'),t('pin','Teleport',teleport,'','#6cc4ff'),t('fx','Effects',effects,'','#c79bff'),t('mode','Mode',mode,'','#7fdc6a'),t('heart','Heal, feed',heal,'','#ff8fa3'),t('up','Levels',levels,'','#a8ea6a'),t('msg','Message',message,'','#8fe3e0'),t('home','Set spawn',spawn,'','#ffb36b'),t('empty','Clear items',empty,'bad'),t('skull','Kill',kill,'bad')]
      :[t('pin','Teleport',teleport,'','#6cc4ff'),t('fx','Effects',effects,'','#c79bff'),t('skull','Remove',kill,'bad')]));
  }
  function mobTools(){const m=mob;sheet(cap(m.label),actions(()=>{mob=m},false))}
  function everyone(){sheet('For everyone',el('p','say','Everyone in the world except Brickie.'),actions(()=>{mob=null;picked='all'},true),btn('plain',"Enchant what they're holding",()=>{mob=null;picked='all';enchant()}))}

  // ---- the world
  const rule=n=>V.rules[n],setRule=(n,v,out)=>send([`/gamerule ${n} ${v}`],'Done.',{out}),flip=(n,l,inv,out)=>{const c=Object.assign(el('input'),{type:'checkbox',checked:rule(n)===!inv});c.dataset.rule=n;c.onchange=async()=>{const want=c.checked;if(!await setRule(n,inv?!want:want,out))c.checked=!want;else V.rules[n]=inv?!want:want};return el('label','tick',c,l)};
  const grid=(o,f)=>el('div','two',o.map(([v,t])=>btn('plain tall',t,e=>f(v,t,e.currentTarget))));
  function time(){const out=reply();sheet('Time of day',grid([['sunrise','Sunrise'],['day','Morning'],['noon','Noon'],['sunset','Sunset'],['night','Night'],['midnight','Midnight']],(v,t,b)=>send(['/time set '+v],`It's ${t.toLowerCase()}.`,{b,out})),rule('dodaylightcycle')===undefined?null:flip('dodaylightcycle','Stop the clock here',true,out),out)}
  function weather(){const out=reply();sheet('Weather',el('div','three',[['clear','Clear'],['rain','Rain'],['thunder','Thunder']].map(([v,t])=>btn('plain tall',t,e=>send(['/weather '+v],v==='clear'?'The sky is clearing.':v==='rain'?'Here comes the rain.':'Here comes the thunder.',{b:e.currentTarget,out})))),rule('doweathercycle')===undefined?null:flip('doweathercycle','Keep it like this',true,out),out)}
  function hard(){const out=reply(),o=[['peaceful','Peaceful'],['easy','Easy'],['normal','Normal'],['hard','Hard']];const r=some(o,(o[V.difficulty]||[])[0],v=>send(['/difficulty '+v],`Difficulty is ${v}.`,{out}));sheet('Difficulty',r,out)}
  function rules(){
    const out=reply(),b=sheet('Game rules',el('div','gap')),body=b.lastChild,G={};for(const[n,l,g]of L.rules)if(rule(n)!==undefined)(G[g]=G[g]||[]).push(flip(n,l,false,out));
    const ks=Object.keys(G);body.append(...(ks.length?ks.flatMap(g=>[el('h2','grp',{Play:'Players',World:'The world',Screen:'On screen',Commands:'Commands'}[g]),...G[g]]):[el('p','say','The game hasn\'t said how its rules are set. You can still change them by typing, such as /gamerule keepinventory true.')]));body.prepend(out);
    const i=setInterval(()=>body.querySelectorAll('input[data-rule]').forEach(c=>{if(document.activeElement!==c&&typeof rule(c.dataset.rule)==='boolean')c.checked=rule(c.dataset.rule)}),1200);sheet.onshut(()=>clearInterval(i))}
  const near=()=>{const m=me(),p=players().find(p=>p.name===m)||players()[0];return p?{sel:q(p.name),name:p.name}:{sel:q(V.me),name:'Brickie'}};
  function summon(){
    const at=near(),out=reply(),b=sheet('Summon by '+at.name,el('div','gap')),body=b.lastChild,first=()=>body.replaceChildren(chooser(L.mobs,'Search mobs',mobLine,then));
    function then(x){let n=1;out.hidden=true;const name=Object.assign(el('input','field'),{placeholder:'No name',maxLength:40}),boss=/^(wither|ender_dragon|warden|elder_guardian|ravager|tnt|lightning_bolt)$/.test(x[0]);
      const run=()=>{const m=name.value.replace(/["\\]/g,'').trim();return send(Array.from({length:n},()=>`/execute at ${at.sel} run summon ${x[0]} ${m?q(m)+' ':''}~ ~ ~`),`${n===1?x[1]+' is':n+' × '+x[1]+' are'} with ${at.name}.`,{b:go,out})},go=btn('go','Summon it',()=>boss?sure(`Summon ${x[1].toLowerCase()}?`,'It can hurt players and wreck what\'s been built nearby.','Summon it',run):run());
      body.replaceChildren(el('div','chosen',el('b','',x[1])),el('label','f','How many',some([[1,'1'],[3,'3'],[5,'5'],[10,'10'],[20,'20']],1,v=>n=v)),el('label','f','Give it a name',name),go,out,btn('plain','Choose another',first))}
    first();
  }
  function find(){
    const at=near(),out=reply(),b=sheet('Find a place',el('div','gap')),body=b.lastChild;let k='structure';
    const draw=()=>body.replaceChildren(el('p','say',`The nearest one to ${at.name}.`),some([['structure','Structures'],['biome','Biomes']],k,v=>{k=v;draw()}),out,chooser(k==='biome'?L.biomes:L.structures,k==='biome'?'Search biomes':'Search structures',line,x=>{tell('odd','Looking. A far-off one can take a while.',out);send([`/execute at ${at.sel} run locate ${k} ${x[0]}`],'',{out})}));
    draw();
  }

  const spotOf=p=>`${mid(p.x)} ${p.y} ${mid(p.z)}`,mid=n=>n<0?`${n+1===0?'-0':n+1}.5`:`${n}.5`;
  function places(){
    const ps=V.places||[],here=players().filter(p=>p.pos);
    sheet('Places',el('div','gap',ps.length?ps.map(p=>btn('host',[el('b','',p.name),el('small','',`X ${p.x}, Y ${p.y}, Z ${p.z}`)],()=>onePlace(p))):el('p','say','Nothing saved yet. Name a spot here, or tap a tile on the Live Map and then Save place.'),
      here.map(p=>btn('plain',`Save where ${p.name} is standing`,()=>place({name:'',x:p.pos[0],y:p.pos[1],z:p.pos[2]},()=>{tick()})))));
  }
  function onePlace(p){
    const out=reply(),ps=players();
    sheet(p.name,el('p','say',`X ${p.x}, Y ${p.y}, Z ${p.z}`),ps.map((a,i)=>btn(i?'plain':'go',`Send ${a.name} there`,e=>send([`/tp ${q(a.name)} ${spotOf(p)}`],`${a.name} went to ${p.name}.`,{b:e.currentTarget,out}))),btn('plain','Send Brickie there',e=>send([`/tp @s ${spotOf(p)}`],`Brickie went to ${p.name}.`,{b:e.currentTarget,out})),out,btn('plain','Show it on the Live Map',()=>show(p)),btn('plain','Rename or remove it',()=>place(p,()=>tick())));
  }

  // ---- typing one
  let asked=0;
  async function hints(){
    const i=$('c-in'),n=++asked;if(i.value)$('c-out').hidden=true;$('c-say').hidden=true;const h=await get('/w/cmd/hint?text='+encodeURIComponent(i.value)).catch(()=>null);if(!h||n!==asked)return;
    $('c-use').replaceChildren(...h.uses.slice(0,3).map(u=>{const m=u.match(/^(.*?)([<[])\*(.*?)([>\]])(.*)$/);return el('p','',m?[m[1],el('b','',m[2]+m[3]+m[4]),m[5]]:u)}));
    $('c-next').replaceChildren(...h.next.map(x=>{const b=btn('',[el('b','',x.show),x.say?el('small','',x.say):''],()=>{const v=i.value;i.value=(/\s$|^$/.test(v)||!v?v:v.slice(0,cut(v)))+x.put;if(!i.value.startsWith('/'))i.value='/'+i.value;i.focus();hints()});b.onpointerdown=e=>e.preventDefault();return b}));
  }
  const cut=v=>{let d=0,s=false,at=0;for(let i=0;i<v.length;i++){const c=v[i];if(c==='"')s=!s;else if(!s&&'[{'.includes(c))d++;else if(!s&&']}'.includes(c))d--;else if(c===' '&&!s&&d<=0)at=i+1}return at||(v[0]==='/'?1:0)};
  async function type(){
    const i=$('c-in'),c=i.value.trim();if(!c||c==='/')return i.focus();i.blur();const run=async()=>{if(await send([c[0]==='/'?c:'/'+c],'',{typed:true,b:$('c-send'),out:$('c-out')})){i.value='';hints()}};
    if(risky(c))sure('Send that?',`"${c}" may reach more than you mean it to, and there's no way to undo it.`+(/@[ae](\s|$)/.test(c)?' It includes Brickie too.':''),'Send it',run);else run();
  }
  function recent(){
    const f=V.fav||[],r=(V.recent||[]).filter(c=>!f.includes(c)),k=J([f,r]);if(k===recKey)return;recKey=k;
    const row=c=>{const s=f.includes(c),b=btn('starb'+(s?' on':''),[svg(I.star)],async()=>{await raw('/w/cmd',{Fav:c});tick()},s?'Remove from favourites':'Keep as a favourite');return el('div','rec',btn('',c,()=>{$('c-in').value=c;hints();$('c-in').scrollIntoView({block:'center'})}),b)};
    $('c-rec').replaceChildren(...(f.length?[el('p','say','Favourites'),...f.map(row)]:[]),...(r.length?[el('p','say','Recent'),...r.slice(0,12).map(row)]:[]));
  }

  // ---- the players
  const faceOf=(n,v)=>{const i=el('img','fc');i.alt='';const p=(P||[]).find(p=>p.name===n);i.src=pic('/w/player/face.png',{name:n,v:v==null?p?p.ver:0:v});return i};
  const icon=(id,c)=>{const i=el('img','ic'+(c||''));i.alt='';i.loading='lazy';i.src=pic('/w/icon.png',{id});return i};
  const roman=n=>['','I','II','III','IV','V','VI','VII','VIII','IX','X'][n]||String(n),oneOnly=new Set(['mending','silk_touch','infinity','flame','channeling','multishot','binding','vanishing','aqua_affinity']);
  const lvl=e=>e.name+(oneOnly.has(e.id)&&e.lvl===1?'':' '+roman(e.lvl)),an=t=>(/^[aeiou]/i.test(t)?'an ':'a ')+t,low=t=>t[0].toLowerCase()+t.slice(1);
  const nameOf=g=>g.label||g.name;
  function away(p){
    if(p.place)return'In '+p.place.replace('The ','the ');if(!p.pos)return'Out of Brickie\'s sight';
    const m=me(),f=m&&m!==p.name?(P.find(x=>x.name===m)||{}).pos:null,o=f||V.at,dy=Math.abs(o[1]-p.pos[1]),d=Math.round(Math.hypot(o[0]-p.pos[0],o[2]-p.pos[2],dy<500?dy:0)),s=d===1?'1 block':d.toLocaleString('en-GB')+' blocks',w=f?'from you':'from Brickie';
    return p.old?`Last seen ${s} ${w}`:d<3?(f?'Right beside you':'Right beside Brickie'):`${s} ${w}`;
  }
  const holds=p=>p.wear&&p.wear[4]?`Holding ${an(low(nameOf(p.wear[4])))}`:'';
  const about=p=>[p.mode,p.level!=null?`level ${p.level}`:''].filter(Boolean).join(', ')||'Finding out about them';
  const wait1=el('p','say',"MapDrop can't see another player yet. It takes a few seconds after Brickie joins.");
  function folk(){
    const k=J([P,V.at,me(),V.buttons&&0]);if(k===folkKey)return;folkKey=k;const m=me(),l=[...P].sort((a,b)=>(b.name===m)-(a.name===m)||a.name.localeCompare(b.name)),w=state()&&state().host?state().host.world:'your world';
    const row=p=>btn('man',[faceOf(p.name,p.ver),el('span','',el('span','nm',el('b','',p.name),p.name===m?el('i','','You'):p.host?el('i','','Host'):null),el('small','',about(p)),el('small',p.place||p.old||!p.pos?'odd':'',[holds(p),away(p)].filter(Boolean).join(', '))),svg('M9 5l7 7-7 7')],()=>goPlayer(p.name));
    const t=(ic,l,f,c)=>{const b=btn('plain ico',[svg(I[ic]),el('span','',l)],f);b.style.setProperty('--i',c);return b};
    $('c-folk').replaceChildren(l.length?el('p','say',`${l.length===1?'1 player':l.length+' players'} in ${w}, and Brickie`):wait1,el('div','gap men',l.map(row)),...(l.length?[el('h2','grp','For everyone'),el('div','two',
      l.length>1?t('pin','Bring to me',()=>withMe(n=>{const o=(P||[]).map(p=>p.name).filter(x=>x!==n);send(o.map(x=>`/tp ${q(x)} ${q(n)}`),`${list(o)} ${o.length>1?'are':'is'} with you.`)}),'#6cc4ff'):null,
      t('give','Give something',forWho('all',give),'#ffc94d'),t('heart','Heal and feed',forWho('all',heal),'#ff8fa3'),t('msg','Send a message',forWho('all',message),'#8fe3e0'),l.length>1?null:t('up','Levels',forWho('all',levels),'#a8ea6a')),btn('plain','More for everyone',everyone)]:[]));
  }

  // ---- one player
  const him=()=>(P||[]).find(p=>p.name===one);
  function openOne(n){one=n;view='about';cellAt='';picks={};pickFor='';oneKey='';$('p-name').textContent=n;$('p-body').textContent='';drop3d();$('p-body').parentNode.scrollTop=0;paintOne();tick(1)}
  function drop3d(){if(person){person.free();person=null}personKey=''}
  function closeOne(){drop3d();oneKey='';one=''}
  const set1=()=>{mob=null;picked=[one]};
  function paintOne(){
    if(!one)return;for(const b of $('p-seg').children)b.setAttribute('aria-pressed',String(b.dataset.k===view));const p=him();
    if(!p){const k='gone';if(oneKey!==k){oneKey=k;drop3d();$('p-body').replaceChildren(el('p','say',`${one} isn't in the world just now.`))}return}
    const g=p.wear||[],bag=p.bag||{},k=J([view,p.mode,p.level,p.health,p.hearts,p.effects,g,p.told,p.place,p.old,view==='about'?[p.pos,V.at,p.ver,p.near]:0,view==='items'?[bag,cellAt,p.slot]:0,view==='ench'?[g[4],picks,p.near]:0,me()]);
    if(person&&view==='about'&&p.skinKey!==0)person.from(q1(p),p.ver+'/'+p.gear);
    if(k===oneKey)return;oneKey=k;if(view!=='about')drop3d();
    if(view==='about')aboutOne(p,g);else if(view==='items')itemsOne(p,bag);else enchOne(p,g[4]);
  }
  const q1=p=>pic('',{name:p.name,v:p.ver+'.'+p.gear}).slice(1);
  let keep3d=null;
  function aboutOne(p,g){
    const b=$('p-body');if(!keep3d||!person){keep3d=el('div','stagep');const cv=el('canvas');cv.setAttribute('role','img');cv.setAttribute('aria-label',`${p.name}, from the front. Drag to turn.`);keep3d.append(cv);if(window.keepGL)cv.dataset.keep=1;try{person=Person(cv)}catch(e){person=null}if(!person){const f=faceOf(p.name,p.ver);f.className='fc huge';keep3d.replaceChildren(f)}else person.from(q1(p),p.ver+'/'+p.gear)}
    const st=(l,v,x)=>v===''||v==null?null:el('div','st',el('small','',l),el('b','',v),x),hp=p.hearts?el('div','hp',Object.assign(el('i'),{style:`width:${Math.max(0,Math.min(100,100*p.health/p.hearts))}%`})):null;
    const parts=[['Helmet',0],['Chestplate',1],['Leggings',2],['Boots',3],['Holding',4],['Off hand',5]].sort((a,b)=>(b[1]===4)-(a[1]===4)),worn=parts.filter(([,i])=>g[i]);
    b.replaceChildren(el('div','hero',keep3d,el('div','sts',st('Health',p.hearts?`${Math.ceil(p.health)} of ${p.hearts}`:'',hp),st('Level',p.level!=null?p.level:''),st('Playing in',p.mode||''),st('Effects',(p.effects||[]).map(e=>e.name+(e.level>1?' '+roman(e.level):'')).join(', ')),st('On',p.on||''),st('Where',away(p)))),
      el('div','two',me()===one?null:actBtn('pin','Take me there','#6cc4ff',()=>withMe(n=>send([`/tp ${q(n)} ${q(one)}`],`You're with ${one}.`))),me()===one?null:actBtn('me','Bring to me','#ffc94d',()=>withMe(n=>send([`/tp ${q(one)} ${q(n)}`],`${one} is with you.`))),actBtn('brick','Send Brickie there','#ff9f6b',()=>send([`/tp @s ${q(one)}`],`Brickie is with ${one}.`)),actBtn('world','Show on the map','#7fdc6a',()=>{if(p.pos)show({x:p.pos[0],z:p.pos[2],who:one});else tell('odd',"MapDrop doesn't know where they are.")})),
      el('h2','grp','Holding and wearing'),worn.length?el('div','gears',worn.map(([l,i])=>btn('gr',[icon(g[i].id,g[i].ench?' ench':''),el('span','',el('b','',nameOf(g[i])),el('small',g[i].ench?'lit':'',g[i].ench?g[i].ench.map(lvl).join(', '):l==='Holding'?'In their hand':'Not enchanted')),svg('M9 5l7 7-7 7')],()=>gearSheet(i,g[i])))):el('p','say',p.told?(p.near?'Nothing. Empty hands, and no armour.':'Nothing, the last time Brickie saw them.'):`Brickie needs to be near ${one} to see this. Send him over with the button above.`),
      el('h2','grp',`For ${one}`),actions(set1,true));
  }
  const actBtn=(ic,l,c,f)=>{const b=btn('plain ico',[svg(I[ic]),el('span','',l)],f);b.style.setProperty('--i',c);return b};
  const SLOT=['slot.armor.head','slot.armor.chest','slot.armor.legs','slot.armor.feet','slot.weapon.mainhand','slot.weapon.offhand'];
  function gearSheet(i,g){sheet(nameOf(g),el('div','chosen',icon(g.id,g.ench?' ench':''),el('span','',g.ench?g.ench.map(lvl).join(', '):'Not enchanted')),i===4?btn('go','Enchant it',()=>{shut();view='ench';paintOne()}):el('p','say','The game can only enchant what a player is holding. Ask them to hold it first.'),el('div','two',btn('plain','Give another',()=>{shut();set1();send([`/give ${q(one)} ${g.id} 1`],`Gave ${one} ${an(low(g.name))}.`)}),btn('plain bad','Take it away',()=>takeSure(g,()=>send([`/replaceitem entity ${q(one)} ${SLOT[i]} 0 air`],`Took ${one}'s ${low(nameOf(g))}.`)))))}
  const takeSure=(g,f)=>sure(`Take ${one}'s ${low(nameOf(g))}?`,g.ench?"It goes for good, enchantments and all. Giving another won't bring those back.":'It goes for good. You can give them another, but not one with the same enchantments or wear.','Take it away',f);

  const PLACES=[['hotbar','Hotbar',9],['bag','Backpack',27],['ender','Ender chest',27]],LOC={hotbar:'slot.hotbar',bag:'slot.inventory',ender:'slot.enderchest'};
  const lookBag=async(o={})=>{const r=await raw('/w/player',{Do:'bag',Name:one,Ender:!!(him()&&him().bag&&him().bag.ender),...o});if(r.error)tell('bad',r.error.split('\n').join(' '));tick(1)};
  function itemsOne(p,bag){
    const b=$('p-body'),out=[],has=bag.secs!=null,ago=bag.secs<60?`${bag.secs<5?'a moment':Math.round(bag.secs/5)*5+' seconds'} ago`:bag.secs<5400?`${Math.round(bag.secs/60)} min ago`:'a while ago';
    if(bag.busy){const m=el('div','meter',el('i'));m.firstChild.style.width=(bag.of?Math.round(100*bag.done/bag.of):0)+'%';out.push(el('p','say',(bag.stage||'Asking the game')+'.'),m)}
    else out.push(el('div','top',el('p','say',has?`Checked ${ago}`:''),has?btn('link','Check again',()=>{cellAt='';lookBag()}):null));
    if(bag.error&&!bag.busy)out.push(el('div','warnbox',el('p','',bag.error.split('\n').join(' '))));
    if(!has&&!bag.busy)out.push(el('div','empty',icon('bundle'),el('p','big',`See what ${one} is carrying`),el('p','say','Brickie asks the game about every slot. It takes a few seconds, and nobody in the world is told.')),btn('go','Look in their bag',()=>lookBag()));
    if(has){const sel=[];for(const[id,t,n]of PLACES){if(id==='ender'&&!bag.ender)continue;const l=bag.items.filter(g=>g.where===id);
        out.push(el('div','top',el('h2','grp',t),el('span','say',l.length===n?'Full':`${n-l.length} empty`)));
        if(l.length)out.push(el('div','cells',l.map(g=>{const k=g.where+g.slot,held=id==='hotbar'&&g.slot===p.slot&&p.near,x=btn('cell'+(held?' held':''),[icon(g.id),g.n>1?el('b','',g.n):null].filter(Boolean),()=>{cellAt=cellAt===k?'':k;paintOne()},`${g.name}, ${g.n}`);x.setAttribute('aria-pressed',String(cellAt===k));if(cellAt===k)sel.push(g);return x})));
        else out.push(el('p','say','Nothing in it.'))}
      if(!bag.ender&&!bag.busy)out.push(btn('plain','Look in their ender chest too',()=>{cellAt='';lookBag({Ender:true})}));
      if(sel[0]){const g=sel[0],held=g.where==='hotbar'&&g.slot===p.slot&&p.near;out.push(el('div','picked',el('div','chosen',icon(g.id),el('span','',el('b','',`${g.n>1?g.n+' × ':''}${g.name}`),el('small','',held?'In their hand':g.where==='hotbar'?`Hotbar, slot ${g.slot+1}`:g.where==='bag'?'Backpack':'Ender chest'))),el('div','three',btn('plain','Give another',async()=>{if(await send([`/give ${q(one)} ${g.id} 1`],`Gave ${one} ${an(low(g.name))}.`))lookBag({Item:g.id})}),btn('plain','Enchant',()=>{if(held){view='ench';paintOne()}else tell('odd',`The game can only enchant what they're holding. Ask ${one} to hold it.`)}),btn('plain bad','Take away',()=>takeSure({...g,ench:null},async()=>{cellAt='';if(await send([`/replaceitem entity ${q(one)} ${LOC[g.where]} ${g.slot} air`],`Took ${one}'s ${low(g.name)}.`))lookBag({Item:g.id})})))))}
      out.push(el('p','say',"The game doesn't say what's enchanted in a backpack, only what's held or worn."))}
    b.replaceChildren(...out);
  }
  let fits={};
  async function enchOne(p,g){
    const b=$('p-body');
    if(!g){b.replaceChildren(el('div','empty',icon('enchanted_book'),el('p','big',p.near?'Their hand is empty':`Brickie can't see ${one}`),el('p','say',p.near?`The game can only enchant what a player is holding. Ask ${one} to hold it, and it shows up here.`:'He has to be near them to see what they\'re holding.')),p.near?'':btn('go','Send Brickie there',()=>send([`/tp @s ${q(one)}`],`Brickie is with ${one}.`)));return}
    if(!fits[g.id])fits[g.id]=await get('/w/player/fits?id='+encodeURIComponent(g.id)).catch(()=>[]);const l=fits[g.id];if(view!=='ench'||!him())return;
    const has=Object.fromEntries((g.ench||[]).map(e=>[e.id,e.lvl])),k=J([g.id,has]);if(pickFor!==k){pickFor=k;picks={...has};oneKey=''}
    const clash=f=>f.clash.find(c=>picks[c]),adds=l.filter(f=>(picks[f.id]||0)>(has[f.id]||0)),head=el('div','chosen big2',icon(g.id,g.ench?' ench':''),el('span','',el('b','',nameOf(g)),el('small','',g.ench?g.ench.map(lvl).join(', '):'Not enchanted yet')));
    if(!l.length){b.replaceChildren(head,el('p','say',"The game has no enchantments for this. Ask them to hold a tool, a weapon or a piece of armour."));return}
    const best=btn('plain','Best of everything',()=>{const n={...has};for(const f of l)if(f.id!=='binding'&&f.id!=='vanishing'&&!f.clash.some(c=>n[c]))n[f.id]=f.max;picks=n;paintOne()});
    const row=f=>{const n=picks[f.id]||0,c=!n&&clash(f),h=has[f.id]||0,put=v=>{if(v)picks[f.id]=v;else delete picks[f.id];paintOne()},m=btn('','−',()=>put(n-1),`Less ${f.name}`),a=btn('','+',()=>put(n+1),`More ${f.name}`);m.disabled=n<=h;a.disabled=n>=f.max||!!c;
      return el('div','enr'+(n?' on':'')+(c?' off':''),el('span','',el('b','',f.name),el('small','',c?`Won't go with ${low((l.find(x=>x.id===c)||{name:c}).name)}`:f.say)),el('span','stepr',m,el('b','',n?(f.max===1?'Yes':roman(n)):'None'),a))};
    b.replaceChildren(head,best,el('div','gap ens',l.map(row)),el('p','say',"The game can add enchantments, but it can't take them off again."),el('div','foot2',Object.assign(btn('go',adds.length?`Add ${adds.length===1?low(adds[0].name):adds.length+' enchantments'}`:'Pick what to add',async e=>{const o=adds.map(f=>`/enchant ${q(one)} ${f.id} ${picks[f.id]}`);if(await send(o,`${adds.length===1?adds[0].name+' is':'They\'re'} on ${one}'s ${low(nameOf(g))}.`,{b:e.currentTarget,quiet:1}))pickFor=''}),{disabled:!adds.length})));
  }

  // ---- keeping up with the game
  const QUICK=['keepinventory','mobgriefing','dofiretick','dodaylightcycle'];
  function make(){
    built=true;const w=(ic,l,f,c)=>{const b=btn('',[svg(I[ic]),el('span','',l)],()=>L&&f());b.style.setProperty('--i',c);return b},inp=Object.assign(el('input','field'),{id:'c-in',placeholder:'/',autocapitalize:'off',autocomplete:'off',spellcheck:false,enterKeyHint:'send'});inp.setAttribute('aria-label','Type a command');inp.oninput=hints;inp.onfocus=hints;inp.onkeydown=e=>{if(e.key==='Enter'){e.preventDefault();type()}};
    const id=(e,i)=>{e.id=i;return e};
    $('c-main').replaceChildren(el('div','tools hue',w('sun','Time',time,'#ffc94d'),w('cloud','Weather',weather,'#8fd0ff'),w('shield','Difficulty',hard,'#ff8f7a'),w('set','Rules',rules,'#8fe3e0'),w('egg','Summon',summon,'#a8ea6a'),w('find','Find',find,'#c79bff'),w('flag','Places',places,'#ff9f6b'),w('cow','Mobs',mobs,'#ffb9d8')),id(el('div','quick'),'c-quick'),
      el('div','top',el('h2','grp','Your buttons'),id(btn('link','Change',()=>{changing=!changing;butKey='';buttons()}),'c-edit')),id(el('div','picks btns'),'c-btns'),
      el('h2','grp','Type a command'),el('div','typed',inp,id(btn('go','Send',type),'c-send')),id(reply(),'c-out'),id(el('div','uses'),'c-use'),id(el('div','nexts'),'c-next'),id(el('div','recs'),'c-rec'));key=recKey=butKey=quickKey='';
  }
  let quickKey='';
  function quick(){ // the switches people reach for most
    const l=QUICK.filter(n=>typeof rule(n)==='boolean'),k=J([l.map(n=>[n,rule(n)]),!!L]);if(k===quickKey||!L)return;quickKey=k;
    $('c-quick').replaceChildren(...l.map(n=>{const r=L.rules.find(r=>r[0]===n);if(!r)return'';const b=btn('sw',[el('span','',r[1]),el('i')],async()=>{const on=!rule(n);b.setAttribute('aria-checked',String(on));if(await setRule(n,on))V.rules[n]=on;else b.setAttribute('aria-checked',String(!on))});b.setAttribute('role','switch');b.setAttribute('aria-checked',String(rule(n)));return b}));
  }
  const setPane=p=>{pane=p;for(const b of $('c-seg').children)b.setAttribute('aria-pressed',String(b.dataset.k===p));$('c-title').textContent=p==='folk'?'Players':'World';folkKey='';tick()};
  let ticking=null;
  async function tick(now){
    if(ticking&&!now)return ticking;const run=(async()=>{await 0;
    const S=state(),j=S&&S.joined;$('c-seg').hidden=!j;$('c-main').hidden=!j||pane!=='world';$('c-folk').hidden=!j||pane!=='folk';$('c-off').hidden=!!j;
    if(!j){L=V=P=null;picked=null;mob=null;built=false;folkKey='';if(one){openTab('cmd');return}const a=join(),dr=(world()||{}).dropped||0,k=J([a.t,cname(),dr]);if($('c-off').dataset.k!==k){$('c-off').dataset.k=k;$('c-off').replaceChildren(...dr?[el('div','warnbox',el('b','',`Your ${cname()} dropped Brickie while he was looking in a bag`),el('p','',dr>1?"That's twice, so MapDrop won't try again in this version. Tap Copy a report in More and send it, and it can be put right.":"Join again and have another go. He'll ask more slowly this time, so it takes about a minute."))]:[],el('p','big','See everyone in your world'),el('p','say',`Their characters, armour and what they're carrying. Give things, enchant them, teleport, or change the weather, without typing on the ${cname()}. Join your world first, and set Brickie to Operator.`),Object.assign(btn('go',a.t,a.f),{disabled:!a.f}))}return}
    const [v,p]=await Promise.all([get('/w/cmd/live').catch(()=>null),get('/w/players'+(one?'?name='+encodeURIComponent(one):'')).catch(()=>null)]);if(!v||!v.joined)return;V=v;
    if(p&&p.joined){if(one&&P){const x=p.players[0];P=x?[...P.filter(o=>o.name!==one),x]:P.filter(o=>o.name!==one)}else P=p.players}P=P||[];
    if(!built)make();if(!L||L.ver!==V.ver)L=await get('/w/cmd/lists').catch(()=>L);
    if(one)paintOne();else if(pane==='folk')folk();else{quick();buttons();recent()}
    })();ticking=run;try{await run}finally{if(ticking===run)ticking=null}
  }
  return{tick,openOne,giveTo:n=>{mob=null;picked=[n];const go=()=>L?give():tick(1).then(()=>L&&give());go()},closeOne,setPane,setView:v=>{view=v;cellAt='';oneKey='';$('p-body').parentNode.scrollTop=0;paintOne()},get one(){return one},get busy(){const p=one&&him();return!!(p&&p.bag&&p.bag.busy)},faceOf,ui:{chooser,line,swatch,some}};
}
