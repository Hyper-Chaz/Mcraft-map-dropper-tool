// The Commands screen: pick who, pick what, or type anything. Everything to choose from comes from the live game.
function Commands({el,btn,svg,hd,J,sheet,shut,copy,cname,state,join,I,place,show}){
  Object.assign(I,{cmd:'M4 5h16v14H4zM7 9l3 3-3 3M12 15h5',give:'M4 10h16v10H4zM3 6h18v4H3zM12 6v14M12 6C8 6 7 2 9.500 2S12 6 12 6zM12 6c4 0 5-4 2.500-4S12 6 12 6z',fx:'M10 3h4M11 3v6l-5 9a2 2 0 0 0 2 3h8a2 2 0 0 0 2-3l-5-9V3M8 15h8',ench:'M11 4l2 5.500 5.500 2-5.500 2L11 19l-2-5.500-5.500-2 5.500-2zM19 16v4M17 18h4',
    mode:'M7 7h10a4 4 0 0 1 4 4v3a3 3 0 0 1-5.500 1.500h-7A3 3 0 0 1 3 14v-3a4 4 0 0 1 4-4zM8 9.500v3M6.500 11h3M16 11h.01',heart:'M12 20s-7.500-4.500-7.500-10A4 4 0 0 1 12 7.500 4 4 0 0 1 19.500 10c0 5.500-7.500 10-7.500 10z',up:'M12 20V5M6 11l6-6 6 6',msg:'M4 5h16v11H10l-4 4v-4H4z',home:'M4 11l8-7 8 7v9H4zM10 20v-5h4v5',
    empty:'M7 8h10l1 12H6zM9 8V6a3 3 0 0 1 6 0v2M10 12l4 4M14 12l-4 4',skull:'M12 3a8 8 0 0 0-5 14v3h10v-3a8 8 0 0 0-5-14zM9 11.500h.01M15 11.500h.01M10.500 20v-2.500M13.500 20v-2.500',sun:'M12 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM12 2v3M12 19v3M2 12h3M19 12h3M5 5l2 2M17 17l2 2M5 19l2-2M17 7l2-2',cloud:'M7 18h10a4 4 0 0 0 .5-8A6 6 0 0 0 6 9.500 4.300 4.300 0 0 0 7 18z',
    shield:'M12 3l8 3v6c0 5-3.500 8-8 9-4.500-1-8-4-8-9V6z',egg:'M12 3c4 0 6.500 6 6.500 10a6.500 6.500 0 0 1-13 0C5.500 9 8 3 12 3zM9 12h.01M13 9h.01M14 15h.01',find:'M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14zM16 16l5 5',star:'M12 4l2.500 5 5.500.800-4 3.900.900 5.500-4.900-2.600-4.900 2.600.900-5.500-4-3.900 5.500-.8z'});
  const $=id=>document.getElementById(id),get=u=>fetch(u,{headers:hd}).then(r=>r.json()),raw=(u,b)=>fetch(u,{method:'POST',headers:hd,body:J(b)}).then(r=>r.json());
  let L=null,V=null,picked=null,mob=null,key='',recKey='',butKey='',built=false,wait=0,changing=false;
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
  function whoRow(){
    const ps=players(),k=J([ps.map(p=>p.name),picked,mob&&[mob.type,mob.id],(V.kinds||[]).length>0]);if(k===key)return;key=k;
    if(picked===null&&ps.length)picked=[(ps.find(p=>p.name===V.who)||ps.find(p=>p.pos)||ps[0]).name];if(Array.isArray(picked))picked=picked.filter(n=>ps.some(p=>p.name===n));
    const on=(b,v)=>{b.setAttribute('aria-pressed',String(v));return b},row=[];
    for(const p of ps)row.push(on(btn('',p.name,()=>{const was=!mob&&Array.isArray(picked)?picked:[];mob=null;picked=was.includes(p.name)?was.filter(n=>n!==p.name):[...was,p.name];if(picked.length===1)raw('/w/cmd',{Who:picked[0]});key='';whoRow()}),!mob&&Array.isArray(picked)&&picked.includes(p.name)));
    if(ps.length>1)row.push(on(btn('','Everyone',()=>{mob=null;picked='all';key='';whoRow()}),!mob&&picked==='all'));
    row.push(on(btn('',mob?cap(mob.label):'Mobs and items',mobs),!!mob));
    $('c-who').replaceChildren(...row);$('c-none').hidden=ps.length>0;$('c-none').textContent=ps.length?'':"MapDrop can't see another player yet. Give it a few seconds.";tools();
  }
  function mobs(){
    const b=sheet('Mobs and items',el('div','gap'),),body=b.lastChild;let open='',k0='';
    const draw=()=>{const ks=V.kinds||[],k=J([open,ks.map(k=>[k.type,k.n]),open&&(ks.find(k=>k.type===open)||{list:[]}).list.map(o=>o.id)]);if(k===k0)return;k0=k;
      const choose=m=>{mob=m;key='';shut();whoRow()},out=[el('p','say',ks.length?`What Brickie can see from where he's standing.`:'Brickie can\'t see any mobs from where he\'s standing. Bring him to you from the Live Map, then look again.')];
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
    tick();return!r.error&&!bad.length;
  }
  // stencil swaps whoever was picked for {who}, so a command can be used again for someone else.
  const stencil=l=>[...new Set(l.map(c=>aims().reduce((c,a)=>c.split(a.sel).join('{who}'),c)))];
  const risky=c=>/^\/?(kill|clear|kick|deop|stop)\b/i.test(c)||/@e(\s|$)/.test(c)&&!/^\/?(testfor|tag)\b/i.test(c);
  function press(b){const run=()=>send(b.lines.flatMap(c=>c.includes('{who}')?aims().map(a=>c.split('{who}').join(a.sel)):[c]),b.name+' is done.',{quiet:1});if(b.lines.some(c=>c.includes('{who}'))&&!need())return;if(b.lines.some(risky))sure(b.name+'?','This button has a command that can\'t be undone.','Do it',run);else run()}
  function button(b){
    const n=Object.assign(el('input','field'),{placeholder:'Name it, such as Movie night',maxLength:40,value:b.name}),t=Object.assign(el('textarea','mono'),{value:b.lines.join('\n'),placeholder:'/time set day\n/weather clear',spellcheck:false,autocapitalize:'off'}),err=el('p','reply bad');n.setAttribute('aria-label','Name');t.setAttribute('aria-label','Commands');err.hidden=true;
    const put=async o=>{const r=await raw('/w/button',o);if(r.error){err.textContent=r.error;err.hidden=false;return}shut();butKey='';tick()};
    sheet(b.id?'Change this button':'A new button',n,t,el('p','say','One command on each line. {who} means whoever is picked at the top of Commands.'),err,btn('go','Save it',()=>put({ID:b.id||'',Name:n.value,Lines:t.value.split('\n')})),b.id?btn('plain bad','Remove this button',()=>put({Do:'drop',ID:b.id})):null);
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
      d.classList.toggle('bare',!m.slice(0,60).some(x=>x[2]&&x[2][0]==='#'));d.replaceChildren(...m.slice(0,60).map(x=>row(x,()=>f(x))),...(m.length>60?[el('p','say',`${m.length-60} more. Type part of the name to narrow it down.`)]:m.length?[]:[el('p','say','Nothing matches that.')]))};
    if(groups){const s=el('div','seg');const ks=Object.keys(groups);g=ks[0];for(const k of[...ks,'All'])s.append(btn('',k,e=>{g=k==='All'?'':k;[...s.children].forEach(b=>b.setAttribute('aria-pressed',String(b===e.currentTarget)));draw()}));s.children[0].setAttribute('aria-pressed','true');box.append(s)}
    i.oninput=draw;box.append(d);draw();return box;
  }
  const line=(x,f)=>btn('row1',[x[2]!==undefined&&typeof x[2]==='string'?swatch(x[2]):null,el('span','',x[1])].filter(Boolean),f);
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
      body.replaceChildren(el('div','chosen',x[2][0]==='#'?swatch(x[2]):'',el('b','',x[1])),el('label','f','How many',row),box,go,out,btn('plain','Choose something else',first))}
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
  const kill=()=>mob?sure(`Remove ${who()}?`,mob.type==='item'?'Every item lying on the ground, anywhere the game has loaded, is gone for good.':mob.id?'It can\'t be brought back, and it may drop its loot.':'This covers every one the game has loaded, not only those near Brickie. That includes pets and any with names.','Remove '+(mob.id?'it':'them'),()=>{const n=who();send(each(a=>`/kill ${a.sel}`),`Removed ${n}.`);mob=null;key='';whoRow()})
    :sure(`Kill ${who()}?`,'They die where they stand. Unless Keep items when you die is on, they drop what they\'re carrying.','Kill',()=>send(each(a=>`/kill ${a.sel}`),`Killed ${who()}.`));
  function tools(){
    const n=aims().length,t=(ic,l,f,p,c)=>{const b=btn(c||'',[svg(I[ic]),el('span','',l)],()=>{if(L&&need())f()});b.disabled=!n||p&&!isP();return b};
    $('c-do').textContent=n?`For ${who()}`:'Pick someone first';
    $('c-acts').replaceChildren(t('give','Give',give,1),t('pin','Teleport',teleport),t('fx','Effects',effects),t('ench','Enchant',enchant,1),t('mode','Mode',mode,1),t('heart','Heal, feed',heal,1),t('up','Levels',levels,1),t('msg','Message',message,1),t('home','Set spawn',spawn,1),t('empty','Clear items',empty,1,'bad'),t('skull',isP()?'Kill':'Remove',kill,0,'bad'));
  }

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
  const near=()=>{const a=isP()&&picked!=='all'?aims()[0]:null,p=players()[0];return a||(p?{sel:q(p.name),name:p.name}:{sel:q(V.me),name:'Brickie'})};
  function summon(){
    const at=near(),out=reply(),b=sheet('Summon by '+at.name,el('div','gap')),body=b.lastChild,first=()=>body.replaceChildren(chooser(L.mobs,'Search mobs',line,then));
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
    const out=reply(),a=isP()&&aims().length?who():'';
    sheet(p.name,el('p','say',`X ${p.x}, Y ${p.y}, Z ${p.z}`),a?btn('go',`Send ${a} there`,e=>send(each(a=>`/tp ${a.sel} ${spotOf(p)}`),`${cap(a)} went to ${p.name}.`,{b:e.currentTarget,out})):el('p','say','Pick a player on the Commands screen to send them there.'),btn('plain','Send Brickie there',e=>send([`/tp @s ${spotOf(p)}`],`Brickie went to ${p.name}.`,{b:e.currentTarget,out})),out,btn('plain','Show it on the Live Map',()=>show(p)),btn('plain','Rename or remove it',()=>place(p,()=>tick())));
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

  // ---- keeping up with the game
  function make(){
    built=true;const w=(ic,l,f)=>btn('',[svg(I[ic]),el('span','',l)],()=>L&&f()),inp=Object.assign(el('input','field'),{id:'c-in',placeholder:'/',autocapitalize:'off',autocomplete:'off',spellcheck:false,enterKeyHint:'send'});inp.setAttribute('aria-label','Type a command');inp.oninput=hints;inp.onfocus=hints;inp.onkeydown=e=>{if(e.key==='Enter'){e.preventDefault();type()}};
    const id=(e,i)=>{e.id=i;return e};
    $('c-main').replaceChildren(id(el('div','picks who'),'c-who'),id(el('p','say'),'c-none'),el('h2','grp',id(el('span'),'c-do')),id(el('div','tools'),'c-acts'),el('h2','grp','The world'),el('div','tools',w('sun','Time',time),w('cloud','Weather',weather),w('shield','Difficulty',hard),w('set','Rules',rules),w('egg','Summon',summon),w('find','Find',find),w('flag','Places',places)),
      el('div','top',el('h2','grp','Your buttons'),id(btn('link','Change',()=>{changing=!changing;butKey='';buttons()}),'c-edit')),id(el('div','picks btns'),'c-btns'),
      el('h2','grp','Type a command'),el('div','typed',inp,id(btn('go','Send',type),'c-send')),id(reply(),'c-out'),id(el('div','uses'),'c-use'),id(el('div','nexts'),'c-next'),id(el('div','recs'),'c-rec'));key=recKey=butKey='';
  }
  async function tick(){
    const S=state(),j=S&&S.joined;$('c-main').hidden=!j;$('c-off').hidden=!!j;
    if(!j){L=V=null;picked=null;mob=null;built=false;const a=join(),k=J([a.t,cname()]);if($('c-off').dataset.k!==k){$('c-off').dataset.k=k;$('c-off').replaceChildren(el('p','big','Run commands from here'),el('p','say',`Give items, change the weather, teleport or summon, without typing on the ${cname()}. Join your world first, and set Brickie to Operator.`),Object.assign(btn('go',a.t,a.f),{disabled:!a.f}))}return}
    const v=await get('/w/cmd/live').catch(()=>null);if(!v||!v.joined)return;V=v;if(!built)make();if(!L||L.ver!==V.ver)L=await get('/w/cmd/lists').catch(()=>L);whoRow();buttons();recent();
  }
  return{tick,ui:{chooser,line,swatch,some}};
}
