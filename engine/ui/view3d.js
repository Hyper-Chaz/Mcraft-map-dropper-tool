// A 3D viewer for block models of any size. Each face is one 20-byte record, drawn with instancing, with its block's
// pattern worked out in the shader, corners shaded, and sunlight, shadow and lamplight read from a small box of light.
// A model comes in square tiles, each in up to four levels of detail. Tiles close to the camera get every block, and
// tiles far away get a simpler version, so nothing is ever left out and a big map stays smooth.
// Drag to turn round what's under your finger, pinch or scroll to zoom in on what's between your fingers, and use two
// fingers to slide along the ground. Tap to ask about a block, double-tap to go closer, or walk about at eye level.
function Viewer(cv){
  const gl=cv.getContext('webgl2',{antialias:true,alpha:false,powerPreference:'high-performance',preserveDrawingBuffer:!!cv.dataset.keep});
  if(!gl)return null;
  const vs=`#version 300 es
  precision highp float;precision highp int;
  layout(location=0)in vec3 p;layout(location=1)in vec2 s;layout(location=2)in uvec2 d;layout(location=3)in vec4 c;layout(location=4)in uvec2 e;layout(location=5)in uint t;
  uniform mat4 m;uniform vec3 eye;uniform float far;uniform vec3 org;
  out vec3 w;out vec2 k;flat out vec3 col;flat out vec3 two;flat out vec4 ao;flat out ivec4 kind;out float fog;
  void main(){
    k=vec2(gl_VertexID&1,gl_VertexID>>1);vec2 z=k*s/16.;vec3 o=p/16.+org;
    if(d.x<2u)o+=vec3(0,z.y,z.x);else if(d.x<4u)o+=vec3(z.x,0,z.y);else o+=vec3(z,0);
    w=o;col=c.rgb;two=vec3(t>>11&31u,t>>5&63u,t&31u)/vec3(31,63,31);
    ao=vec4(e.x&3u,e.x>>2&3u,e.x>>4&3u,e.x>>6&3u)/3.;
    kind=ivec4(d.x,d.y,e.y,c.a*255.+.5); // which way it faces, how speckled, which pattern, see-through or glowing
    gl_Position=m*vec4(o,1);fog=clamp((distance(o,eye)-far*.75)/(far*1.2),0.,.6);
  }`;
  const fs=`#version 300 es
  precision highp float;precision highp int;precision mediump sampler3D;
  in vec3 w;in vec2 k;flat in vec3 col;flat in vec3 two;flat in vec4 ao;flat in ivec4 kind;in float fog;
  uniform vec3 eye;uniform vec3 org;uniform float cut;uniform float flatly;uniform vec4 zone;uniform sampler3D lit;uniform vec3 dims;uniform vec2 lay;out vec4 o;
  float h(ivec3 v){uvec3 u=uvec3(v)*uvec3(1597334673u,3812015801u,2798796415u);uint n=(u.x^u.y^u.z)*1597334673u;n^=n>>15;n*=2246822519u;n^=n>>13;return float(n&0xffffu)/65535.;}
  const vec3 sun=vec3(.417,.805,.423);
  void main(){
    if(flatly>0.){o=vec4(col*flatly,flatly);return;}
    if(w.y>cut+.001)discard;
    int f=kind.x,pat=kind.z;float sgn=(f&1)==0?1.:-1.;
    vec3 n=f<2?vec3(sgn,0,0):f<4?vec3(0,sgn,0):vec3(0,0,sgn);
    vec3 a=w-n*.03;ivec3 b=ivec3(floor(a));
    vec2 t=f<2?w.zy:f<4?w.xz:w.xy;ivec2 px=ivec2(floor(t*16.)),q=px&15;int side=f<2?b.x:f<4?b.y:b.z;
    float fw=max(length(dFdx(w)),length(dFdy(w)))*16.;
    float det=1.-smoothstep(.8,3.2,fw),mid=1.-smoothstep(3.,11.,fw); // fine detail goes first, then block edges
    float r1=h(ivec3(px,side)),r2=h(ivec3(px>>2,side+91)),r3=h(b);
    float amp=float(kind.y)/62.,g=(r1-.5)*amp*det+(r2-.5)*amp*.45*mid,m=1.;vec3 c=col;bool glass=false;float al=1.;
    if(pat==1||pat==22){ // boards, and doors
      if(pat==22&&q.x>2&&q.x<13&&q.x!=7&&q.x!=8&&((q.y>1&&q.y<7)||(q.y>8&&q.y<14)))m=1.-.16*mid;
      int row=px.y>>2;float j=h(ivec3(row,side,b.x+b.z));int cutx=int(j*16.);
      if((px.y&3)==0)m*=1.-.24*mid;else if(q.x==cutx)m*=1.-.18*det;
      m*=1.+(h(ivec3(px.x>>2,px.y,side))-.5)*.13*det+(j-.5)*.09*mid;
    }else if(pat==2){int row=px.y>>2;if((px.y&3)==0||((px.x+((row&1)*4))&7)==0){c=mix(c,vec3(.70,.67,.63),.5*mid);}else m=1.+(h(ivec3((px.x+(row&1)*4)>>3,row,side))-.5)*.2*mid;}
    else if(pat==3){int row=px.y>>3,x=(px.x+(row&1)*8)&15,y=px.y&7;if(y==0||x==0)m=1.-.3*mid;else if(y==7||x==15)m=1.+.12*mid;else m=1.+(h(ivec3((px.x+(row&1)*8)>>4,row,side))-.5)*.1*mid;}
    else if(pat==4){float v=h(ivec3(f<4?px.x:px.x,px.y>>3,side));m=1.+(h(ivec3(px.x,side,7))-.5)*.34*det*step(.2,v)+(h(ivec3(px.x>>1,px.y>>2,side))-.5)*.14*mid;}
    else if(pat==5){vec2 z=abs(vec2(q)-7.5);float d=max(z.x,z.y);if(d>7.)c=mix(c,two,.85);else m=1.-.17*mod(floor(d*.5+.01),2.)*mid;}
    else if(pat==6){float v=r1*.6+h(ivec3(px>>1,side+17))*.4;m=v<.32?1.-.42*mid:v>.72?1.+.2*mid:1.;}
    else if(pat==7){glass=true;}
    else if(pat==8){float v=h(ivec3((px+ivec2(h(ivec3(px.y>>1,b.x,b.z))*2.,0))>>1,side+b.y*7+b.x));bool in1=q.x>1&&q.x<14&&q.y>1&&q.y<14;if(v<.26&&in1){c=two;m=1.+(r1-.5)*.3*det;}else if(v<.36&&in1)m=1.-.2*det;}
    else if(pat==9){int e=13-int(h(ivec3(px.x,side,b.y))*2.6);if(q.y>=e){c=two;m=.94;}else if(q.y==e-1)m=1.-.18*mid;}
    else if(pat==10){vec2 u=t*3.+.13;vec2 i=floor(u);float d1=9.,d2=9.;for(int y=-1;y<2;y++)for(int x=-1;x<2;x++){vec2 z=i+vec2(x,y);ivec2 zi=ivec2(z);vec2 s=z+.18+.64*vec2(h(ivec3(zi,side)),h(ivec3(zi,side+40)));float d=distance((vec2(px)+.5)/16.*3.+.13,s);if(d<d1){d2=d1;d1=d;m=1.+(h(ivec3(zi,side+9))-.5)*.3*mid;}else if(d<d2)d2=d;}if(d2-d1<.13)m*=1.-.34*mid;}
    else if(pat==11)m=1.+((((px.x+px.y)&1)==0?.05:-.05)+(((px.x>>1)&1)==((px.y>>1)&1)?.03:-.03))*det;
    else if(pat==12){if(q.x==0||q.y==0)m=1.-.2*mid;else if(q.x==15||q.y==15)m=1.+.13*mid;}
    else if(pat==13){ivec2 z=px&7;if(z.x==0||z.y==0)m=1.-.27*mid;else m=1.+(h(ivec3(px>>3,side))-.5)*.14*mid;}
    else if(pat==14){int y=px.y&7;if(y==0||y==7||q.x==0||q.x==15)m=.86;else{float v=h(ivec3(px.x>>1,px.y>>3,side));c=mix(v<.25?vec3(.55,.18,.15):v<.5?vec3(.2,.33,.45):v<.75?vec3(.28,.42,.22):vec3(.62,.5,.28),c*.5,1.-mid);if(y==6&&v>.4)c*=.45;m=(px.x&1)==0?.86:1.05;}}
    else if(pat==15){m=1.+(h(ivec3(px.x>>3,px.y,side))-.5)*.4*det;if(q.y==4||q.y==11)c=mix(c,vec3(.55,.2,.12),.75*mid);}
    else if(pat==16){ivec2 z=px&7;if(z.x==0||z.y==0)m=1.-.25*mid;else if(z.x==7||z.y==7)m=1.+.14*mid;}
    else if(pat==17){m=1.+(h(ivec3(px.x>>2,px.y>>1,side))-.5)*.1*mid;}
    else if(pat==20){ivec2 z=min(q,15-q);int d=(z.x+z.y)&7;if(d<2)c=mix(c,c*.6,mid);else if(d==4)c=mix(c,vec3(1),.42*mid);}
    else if(pat==21)m=(px.y&3)<1?1.-.24*mid:1.;
    c*=m*(1.+g+(r3-.5)*.05);
    vec3 v=normalize(eye-w);
    if((kind.w&1)==1){
      if(pat==17){float z=pow(1.-clamp(abs(dot(v,n)),0.,1.),3.);al=mix(.7,.92,z);c=mix(c,vec3(.62,.79,.83),.12+z*.45);}
      else if(glass){bool edge=q.x==0||q.y==0||q.x==15||q.y==15;int z=q.x+q.y;bool glint=(z>9&&z<12&&q.x>2&&q.x<9)||(z>19&&z<21&&q.x>7&&q.x<13);al=edge?mix(.5,.85,mid):glint?mix(.4,.62,det):.34;if(edge||glint)c=mix(c,vec3(1),.3*mid);}
      else al=.62;
    }
    vec3 at=((w-org+n*.55-vec3(0,lay.x*lay.y,0))/lay.y*.5+1.)/dims,L=texture(lit,at.xzy).rgb;
    float shade=mix(mix(ao.x,ao.y,k.x),mix(ao.w,ao.z,k.x),k.y);shade=.5+.5*shade;
    float lamp=(L.b*L.b*.75+L.b*.35)*mix(1.,.3,L.g),day=smoothstep(.2,.8,L.r)*max(0.,dot(n,sun));
    vec3 light=vec3(1.09,1.01,.88)*day*.62+vec3(.93,1.,1.07)*(n.y>.5?.62:n.y<-.5?.42:f<2?.57:.62)*(.56+.44*min(1.,L.g*1.35))*shade+vec3(1.15,.8,.42)*lamp*(.4+.6*shade);
    if((kind.w&2)==2)light=max(light,vec3(1.12));
    c*=light;
    c=mix(c,vec3(.63,.76,.76),fog);
    float out1=max(max(zone.x-w.x,w.x-zone.z),max(zone.y-w.z,w.z-zone.w));al*=1.-smoothstep(3.,15.5,out1);
    o=vec4(c*al,al);
  }`;
  const bs=`#version 300 es
  precision highp float;uniform vec4 lens;uniform mat3 turn;out vec3 r;
  void main(){vec2 k=vec2(gl_VertexID&1,gl_VertexID>>1)*2.-1.;gl_Position=vec4(k,.9999,1);r=turn*vec3(k/lens.xy,1);}`;
  const bf=`#version 300 es
  precision highp float;in vec3 r;out vec4 o;
  void main(){float y=normalize(r).y;vec3 c=y>0.?mix(vec3(.69,.82,.81),vec3(.27,.52,.63),pow(y,.6)):mix(vec3(.63,.76,.76),vec3(.17,.30,.34),pow(min(1.,-y*1.15),.55));
    c+=(fract(sin(dot(gl_FragCoord.xy,vec2(12.9898,78.233)))*43758.5453)-.5)/160.;o=vec4(c,1);}`;
  // how far away the thing under a finger is, packed into a colour
  const pf=`#version 300 es
  precision highp float;precision highp int;
  in vec3 w;uniform vec3 eye;uniform float cut;out vec4 o;
  void main(){if(w.y>cut+.001)discard;float d=min(.99999,distance(w,eye)/16384.);vec3 e=fract(d*vec3(1.,255.,65025.));o=vec4(e.x-e.y/255.,e.y-e.z/255.,e.z,1.);}`;
  const sh=(t,s)=>{const x=gl.createShader(t);gl.shaderSource(x,s);gl.compileShader(x);if(!gl.getShaderParameter(x,gl.COMPILE_STATUS))throw Error(gl.getShaderInfoLog(x));return x};
  const link=(a,b)=>{const p=gl.createProgram();gl.attachShader(p,sh(gl.VERTEX_SHADER,a));gl.attachShader(p,sh(gl.FRAGMENT_SHADER,b));gl.linkProgram(p);if(!gl.getProgramParameter(p,gl.LINK_STATUS))throw Error(gl.getProgramInfoLog(p));return p};
  const pr=link(vs,fs),back=link(bs,bf),feel=link(vs,pf),places=(p,l)=>Object.fromEntries(l.map(n=>[n,gl.getUniformLocation(p,n)]));
  const U=places(pr,['m','eye','far','cut','org','flatly','zone','lit','dims','lay']),B=places(back,['lens','turn']),F=places(feel,['m','eye','cut','org','far']),none=gl.createVertexArray();
  const budget=900000,hold=2600000; // faces drawn at once, and faces kept ready
  const lanes=Math.max(2,Math.min(5,(navigator.hardwareConcurrency||4)-1)); // tiles fetched at once
  let tiles=[],old=[],scene=null,gen=0,size=[16,16,16],yaw=.7,pitch=.55,dist=40,look=[8,4,8],cut=1e4,alive=true,spin=0,busy=0,marked=null,mark=null,clock=0,planned=0,eye=[0,0,0],PV=null,fly=0,lens=[1,1],walk=null;

  // ---- pieces of the picture
  const S=20,attrs=(a,b,o)=>{gl.bindVertexArray(a);gl.bindBuffer(gl.ARRAY_BUFFER,b);
    [[0,3,gl.UNSIGNED_SHORT,0,0],[1,2,gl.UNSIGNED_SHORT,0,6],[2,2,gl.UNSIGNED_BYTE,2,10],[3,4,gl.UNSIGNED_BYTE,1,12],[4,2,gl.UNSIGNED_BYTE,2,16],[5,1,gl.UNSIGNED_SHORT,2,18]].forEach(([i,k,t,how,at])=>{gl.enableVertexAttribArray(i);if(how>1)gl.vertexAttribIPointer(i,k,t,S,o+at);else gl.vertexAttribPointer(i,k,t,!!how,S,o+at);gl.vertexAttribDivisor(i,1)})};
  const cube=(w,h,d,data)=>{const x=gl.createTexture();gl.activeTexture(gl.TEXTURE0);gl.bindTexture(gl.TEXTURE_3D,x);gl.pixelStorei(gl.UNPACK_ALIGNMENT,1);gl.texImage3D(gl.TEXTURE_3D,0,gl.RGB8,w,h,d,0,gl.RGB,gl.UNSIGNED_BYTE,data);for(const [k,v] of [[gl.TEXTURE_MIN_FILTER,gl.LINEAR],[gl.TEXTURE_MAG_FILTER,gl.LINEAR],[gl.TEXTURE_WRAP_S,gl.CLAMP_TO_EDGE],[gl.TEXTURE_WRAP_T,gl.CLAMP_TO_EDGE],[gl.TEXTURE_WRAP_R,gl.CLAMP_TO_EDGE]])gl.texParameteri(gl.TEXTURE_3D,k,v);return x};
  function part(ab){ // one tile on the graphics chip: seven runs of faces, by the way they face, and a box of light
    if(!ab||ab.byteLength<64)return{n:0,runs:[]};
    const v=new DataView(ab),N=i=>v.getInt32(i*4,true);if(N(0)!==0x3256444d)throw Error('This part of the picture arrived damaged.');
    const b=gl.createBuffer();let n=0;const runs=[];for(let i=0;i<7;i++){runs.push({n:N(1+i),at:n});n+=N(1+i)}
    gl.bindBuffer(gl.ARRAY_BUFFER,b);gl.bufferData(gl.ARRAY_BUFFER,new Uint8Array(ab,64,n*S),gl.STATIC_DRAW);
    for(const r of runs)if(r.n){r.va=gl.createVertexArray();attrs(r.va,b,r.at*S)}
    const d=[N(8),N(9),N(10)];return{b,n,runs,tex:cube(d[0],d[1],d[2],new Uint8Array(ab,64+n*S,d[0]*d[1]*d[2]*3)),dims:[d[0],d[2],d[1]],y0:N(11),f:N(12),x:N(13),z:N(14)};
  }
  const bin=p=>{if(!p||!p.b)return;gl.deleteBuffer(p.b);if(p.tex)gl.deleteTexture(p.tex);for(const r of p.runs)if(r.va)gl.deleteVertexArray(r.va)};
  const wipe=l=>l.forEach(t=>t.lod.forEach(bin));
  const quads=l=>{const o=new Uint8Array(l.length*S),v=new DataView(o.buffer);l.forEach((r,i)=>{const p=i*S;for(let k=0;k<5;k++)v.setUint16(p+k*2,r[k],true);o[p+10]=r[5];o.set(r[6],p+12)});
    const b=gl.createBuffer(),va=gl.createVertexArray();gl.bindBuffer(gl.ARRAY_BUFFER,b);gl.bufferData(gl.ARRAY_BUFFER,o,gl.STATIC_DRAW);attrs(va,b,0);return{b,n:l.length,runs:[{n:l.length,va}]}};

  // ---- which tiles, and how finely
  const near=t=>Math.hypot(Math.max(t.x1-eye[0],0,eye[0]-t.x2),Math.max(eye[1]-size[1],0,-eye[1]),Math.max(t.z1-eye[2],0,eye[2]-t.z2));
  const guess=(t,l)=>{if(t.lod[l])return t.lod[l].n;for(let d=1;d<4;d++){if(t.lod[l+d])return t.lod[l+d].n*4**d;if(t.lod[l-d])return t.lod[l-d].n/4**d}return 60000/4**l};
  function plan(){
    planned=performance.now();if(!scene)return;
    const H=Math.max(200,cv.clientHeight),px=H/(2*Math.tan(.42)); // screen points a block takes, one block away
    let k=1.25,all;
    for(let i=0;i<14;i++,k*=1.35){all=0;for(const t of tiles){const l=Math.log2(k*Math.max(1,near(t))/px)+.35;t.want=scene.few?0:Math.max(0,Math.min(3,Math.ceil(l)));all+=guess(t,t.want)}if(all<=budget)break}
    pump();
  }
  function pump(){
    while(alive&&scene&&busy<lanes){
      let best=null,score=1e18;
      for(const t of tiles){if(t.wait)continue;
        const blank=!t.lod.some(Boolean),l=blank&&!scene.few?Math.max(t.want,2):t.want;if(t.lod[l])continue;
        const s=near(t)+(blank?0:1e6);if(s<score){score=s;best=[t,l]}}
      if(!best)return;
      const [t,l]=best,g=gen;t.wait=true;busy++;
      scene.get(t.x,t.z,l,scene.cut||0).then(r=>{busy--;t.wait=false;if(g!==gen||!alive)return;t.lod[l]=part(r);if(old.length&&tiles.every(t=>t.lod.some(Boolean))){wipe(old);old=[]}
          tidy();if(!scene.first){scene.first=true;if(!scene.few&&scene.ready)scene.ready()}if(!scene.whole&&tiles.every(t=>t.lod.some(Boolean))){scene.whole=true;if(scene.ready)scene.ready()}draw();plan()},
        e=>{busy--;t.wait=false;if(g!==gen)return;t.lod[l]=t.lod[l]||part(null);if(scene.failed)scene.failed(e)});
    }
  }
  function tidy(){ // let go of what isn't being shown, farthest first
    let n=0;for(const t of tiles)for(const p of t.lod)if(p)n+=p.n;if(n<hold)return;
    for(const t of [...tiles].sort((a,b)=>near(b)-near(a)))for(let l=0;l<4;l++){if(t.lod[l]&&l!==t.want&&t.lod.filter(Boolean).length>1){n-=t.lod[l].n;bin(t.lod[l]);t.lod[l]=undefined;if(n<hold*.8)return}}
  }
  const pickLod=t=>{for(let d=0;d<4;d++){const a=t.lod[t.want+d]||t.lod[t.want-d];if(a)return a}return null};

  // open shows a model: s has its size, its ground layer, the tile size, and get(x,z,lod), which fetches one tile
  const RIM=16; // the engine adds this much lawn round a build
  function lay(){tiles=[];const s=scene,r=s.grass?RIM:0;for(let z=0;z*s.tile<s.d;z++)for(let x=0;x*s.tile<s.w;x++){const X=(x+1)*s.tile>=s.w,Z=(z+1)*s.tile>=s.d;tiles.push({x,z,x1:x?x*s.tile:-r,z1:z?z*s.tile:-r,x2:X?s.w+r:(x+1)*s.tile,z2:Z?s.d+r:(z+1)*s.tile,lod:[],want:0,wait:false})}}
  function open(s,keep){
    gen++;busy=0;clearTimeout(cutter);wipe(old);old=keep?tiles:(wipe(tiles),[]);scene=s;size=[s.w,s.h,s.d];cut=1e4;plots.clear();if(walk&&!keep)leave();if(!keep)views.length=0;setMark(null);lay();s.few=tiles.length<=2;
    if(!keep)home();else{aim();plan()}draw();
  }
  function load(ab,sz,keep,ground){open({w:sz[0],h:sz[1],d:sz[2],ground,tile:65536,grass:ground!=null,get:()=>new Promise(()=>{})},keep);tiles[0].lod[0]=part(ab);wipe(old);old=[]}
  // slice hides the layers above a height. A moment later the engine draws the tiles again, so the cut walls look solid.
  let cutter=0;
  function slice(h){
    cut=h>=1e4?1e4:Math.max(1,Math.round(h));draw();clearTimeout(cutter);if(!scene)return;
    cutter=setTimeout(()=>{const c=cut>=1e4?0:cut;if(!scene||c===(scene.cut||0))return;scene.cut=c;gen++;busy=0;
      const was=tiles;lay();if(old.length)was.forEach((t,i)=>{if(!t.lod.some(Boolean)){t.lod=old[i].lod;old[i].lod=[]}});wipe(old);old=was;plan()},200);
  }

  // ---- the camera
  const far=()=>Math.max(200,Math.hypot(...size)*2.4);
  function aim(){
    const cp=Math.cos(pitch);eye=[look[0]+Math.sin(yaw)*cp*dist,look[1]+Math.sin(pitch)*dist,look[2]+Math.cos(yaw)*cp*dist];
    const e=eye,f=[look[0]-e[0],look[1]-e[1],look[2]-e[2]].map(v=>v/dist),rt=[-f[2],0,f[0]],rl=Math.hypot(rt[0],rt[2])||1;rt[0]/=rl;rt[2]/=rl;
    const up=[rt[1]*f[2]-rt[2]*f[1],rt[2]*f[0]-rt[0]*f[2],rt[0]*f[1]-rt[1]*f[0]],dt=a=>-(a[0]*e[0]+a[1]*e[1]+a[2]*e[2]);
    const V=[rt[0],up[0],-f[0],0,rt[1],up[1],-f[1],0,rt[2],up[2],-f[2],0,dt(rt),dt(up),-dt(f),1],W=cv.width||1,H=cv.height||1;
    const n=Math.max(.12,Math.min(1.5,dist*.02)),fr=dist*4+800,t=1/Math.tan(.42),P=[t*H/W,0,0,0,0,t,0,0,0,0,(fr+n)/(n-fr),-1,0,0,2*fr*n/(n-fr),0];if(W<H){P[0]=t*.8;P[5]=t*.8*W/H}
    lens=[P[0],P[5]];PV=mul(P,V);return{f,rt,up};
  }
  function home(){look=[size[0]/2,size[1]*.42,size[2]/2];const tall=cv.clientHeight>cv.clientWidth*1.25;dist=Math.hypot(size[0],size[1]*(tall?.7:1.15),size[2])*(tall?.84:.98)+3;yaw=.62;pitch=.5;aim();plan();draw()}
  const mul=(a,b)=>{const o=new Float32Array(16);for(let i=0;i<4;i++)for(let j=0;j<4;j++)for(let k=0;k<4;k++)o[j*4+i]+=a[k*4+i]*b[j*4+k];return o};
  const seen=(t,PM=PV)=>{ // could any of this tile be on the screen?
    let l=0,r=0,b=0,a=0,n=0;for(let i=0;i<8;i++){const x=i&1?t.x2:t.x1,y=i&2?size[1]:0,z=i&4?t.z2:t.z1,X=PM[0]*x+PM[4]*y+PM[8]*z+PM[12],Y=PM[1]*x+PM[5]*y+PM[9]*z+PM[13],w=PM[3]*x+PM[7]*y+PM[11]*z+PM[15];if(X<-w)l++;if(X>w)r++;if(Y<-w)b++;if(Y>w)a++;if(w<=0)n++}
    return l<8&&r<8&&b<8&&a<8&&n<8};
  // While you're moving, a slow phone gets a slightly softer picture. It sharpens when you stop.
  let shown=0,soft=1,moving=0,prev=0,pace=16,rest=0;
  function pass(t,p,r){gl.uniform3f(U.org,p.x,0,p.z);gl.uniform3fv(U.dims,p.dims);gl.uniform2f(U.lay,p.y0,p.f);gl.bindTexture(gl.TEXTURE_3D,p.tex);for(const i of r){gl.bindVertexArray(p.runs[i].va);gl.drawArraysInstanced(gl.TRIANGLE_STRIP,0,4,p.runs[i].n)}}
  function frame(){
    if(!alive)return;
    const now=performance.now(),go=now-moving<120;
    if(go&&now-prev<250){pace+=(now-prev-pace)*.2;if(pace>30&&soft>.5){soft=Math.max(.5,soft-.12);pace=20}else if(pace<14&&soft<1)soft=Math.min(1,soft+.04)}prev=now;
    if(go&&soft<1){clearTimeout(rest);rest=setTimeout(draw,170)}
    const r=Math.min(2,devicePixelRatio||1)*(go?soft:1),W=Math.max(1,cv.clientWidth*r|0),H=Math.max(1,cv.clientHeight*r|0);if(cv.width!==W||cv.height!==H){cv.width=W;cv.height=H}
    gl.viewport(0,0,W,H);gl.clearColor(0,0,0,0);gl.clear(gl.COLOR_BUFFER_BIT|gl.DEPTH_BUFFER_BIT);shown=0;if(!scene)return;
    const c=aim();gl.disable(gl.DEPTH_TEST);gl.disable(gl.BLEND);gl.useProgram(back);gl.uniform4f(B.lens,lens[0],lens[1],0,0);gl.uniformMatrix3fv(B.turn,false,[...c.rt,...c.up,...c.f]);gl.bindVertexArray(none);gl.drawArrays(gl.TRIANGLE_STRIP,0,4);
    gl.useProgram(pr);gl.enable(gl.DEPTH_TEST);gl.activeTexture(gl.TEXTURE0);gl.uniform1i(U.lit,0);gl.blendFunc(gl.ONE,gl.ONE_MINUS_SRC_ALPHA);
    gl.uniformMatrix4fv(U.m,false,PV);gl.uniform3fv(U.eye,eye);gl.uniform1f(U.far,dist+Math.hypot(...size)/2);gl.uniform1f(U.cut,cut);gl.uniform1f(U.flatly,0);gl.uniform4f(U.zone,0,0,size[0],size[2]);
    const l=tiles.map((t,i)=>{const p=t.lod.some(Boolean)?pickLod(t):old.length===tiles.length&&old[i].lod.some(Boolean)?pickLod(old[i]):null;return[t,p,near(t)]}).filter(a=>a[1]&&a[1].n&&seen(a[0])).sort((a,b)=>a[2]-b[2]);
    if(!l.length&&old.length&&old.length!==tiles.length)for(const t of old){const p=pickLod(t);if(p&&p.n&&seen(t))l.push([t,p,near(t)])}
    const [ex,ey,ez]=eye;gl.enable(gl.BLEND);
    for(const [t,p] of l){const g=[ex>t.x1,ex<t.x2,ey>0,ey<size[1],ez>t.z1,ez<t.z2],r=[0,1,2,3,4,5].filter(i=>g[i]&&p.runs[i].n);for(const i of r)shown+=p.runs[i].n;if(r.length)pass(t,p,r)}
    for(const [t,p] of l.reverse())if(p.runs[6].n)pass(t,p,[6]);
    if(mark){gl.uniform3f(U.org,mark.at[0]-1,mark.at[1]-1,mark.at[2]-1);gl.bindVertexArray(mark.runs[0].va);gl.disable(gl.DEPTH_TEST);gl.uniform1f(U.flatly,.35);gl.drawArraysInstanced(gl.TRIANGLE_STRIP,0,4,mark.n);gl.enable(gl.DEPTH_TEST);gl.uniform1f(U.flatly,1);gl.drawArraysInstanced(gl.TRIANGLE_STRIP,0,4,mark.n)}
  }
  function draw(){if(!spin)spin=requestAnimationFrame(()=>{spin=0;frame()});if(performance.now()-planned>140)plan();else{clearTimeout(clock);clock=setTimeout(()=>{aim();plan()},150)}}

  // ---- the frame round the chosen block, thicker from far away so it can still be seen
  function setMark(p){
    bin(mark);mark=null;marked=p;if(!p)return draw();
    const d=Math.hypot(p[0]-eye[0],p[1]-eye[1],p[2]-eye[2]),t=Math.max(1,Math.min(5,Math.round(d/45))),a=16-t,b=32+t,c=[0xff,0xd2,0x4a],l=[];
    const box=(x1,y1,z1,x2,y2,z2)=>l.push([x2,y1,z1,z2-z1,y2-y1,0],[x1,y1,z1,z2-z1,y2-y1,1],[x1,y2,z1,x2-x1,z2-z1,2],[x1,y1,z1,x2-x1,z2-z1,3],[x1,y1,z2,x2-x1,y2-y1,4],[x1,y1,z1,x2-x1,y2-y1,5]);
    for(const i of[a,b-t])for(const j of[a,b-t]){box(a,i,j,b,i+t,j+t);box(i,a,j,i+t,b,j+t);box(i,j,a,i+t,j+t,b)}
    mark=quads(l.map(q=>[...q,c]));mark.at=p;mark.t=t;draw();
  }
  const remark=()=>{if(marked&&mark){const d=Math.hypot(marked[0]-eye[0],marked[1]-eye[1],marked[2]-eye[2]);if(Math.abs(Math.max(1,Math.min(5,Math.round(d/45)))-mark.t)>=1)setMark(marked)}};
  function ray(x,y){const c=aim(),b=cv.getBoundingClientRect(),X=((x-b.left)/b.width*2-1)/lens[0],Y=(1-(y-b.top)/b.height*2)/lens[1];return{o:[...eye],d:[0,1,2].map(i=>c.f[i]+c.rt[i]*X+c.up[i]*Y),cut:Math.min(cut,1e4)}}
  // ---- where things are
  // feelAt finds what's under a point of the screen: its place in the model, or null for the sky. It draws just that spot,
  // nine pixels of it, and reads back how far away it is. The same pieces are used as for the picture, so what you see is what
  // you touch.
  let probe=null;
  function feelAt(x,y){
    if(!scene||!tiles.length||!alive)return null;const c=aim(),b=cv.getBoundingClientRect(),X=(x-b.left)/b.width*2-1,Y=1-(y-b.top)/b.height*2;
    if(!probe){const t=gl.createTexture(),d=gl.createRenderbuffer(),f=gl.createFramebuffer();gl.activeTexture(gl.TEXTURE0);gl.bindTexture(gl.TEXTURE_2D,t);gl.texStorage2D(gl.TEXTURE_2D,1,gl.RGBA8,3,3);gl.bindRenderbuffer(gl.RENDERBUFFER,d);gl.renderbufferStorage(gl.RENDERBUFFER,gl.DEPTH_COMPONENT16,3,3);
      gl.bindFramebuffer(gl.FRAMEBUFFER,f);gl.framebufferTexture2D(gl.FRAMEBUFFER,gl.COLOR_ATTACHMENT0,gl.TEXTURE_2D,t,0);gl.framebufferRenderbuffer(gl.FRAMEBUFFER,gl.DEPTH_ATTACHMENT,gl.RENDERBUFFER,d);probe=f}
    const sx=b.width/9,sy=b.height/9,M=new Float32Array([sx,0,0,0,0,sy,0,0,0,0,1,0,-X*sx,-Y*sy,0,1]),P=mul(M,PV),got=new Uint8Array(36),[ex,ey,ez]=eye;
    gl.bindFramebuffer(gl.FRAMEBUFFER,probe);gl.viewport(0,0,3,3);gl.clearColor(0,0,0,0);gl.clear(gl.COLOR_BUFFER_BIT|gl.DEPTH_BUFFER_BIT);gl.useProgram(feel);gl.disable(gl.BLEND);gl.enable(gl.DEPTH_TEST);
    gl.uniformMatrix4fv(F.m,false,P);gl.uniform3fv(F.eye,eye);gl.uniform1f(F.cut,cut);gl.uniform1f(F.far,1e5);
    tiles.forEach((t,i)=>{if(!seen(t,P))return;const p=t.lod.some(Boolean)?pickLod(t):old.length===tiles.length?pickLod(old[i]):null;if(!p||!p.n)return;const g=[ex>t.x1,ex<t.x2,ey>0,ey<size[1],ez>t.z1,ez<t.z2,true];
      gl.uniform3f(F.org,p.x,0,p.z);p.runs.forEach((r,k)=>{if(r.n&&g[k]){gl.bindVertexArray(r.va);gl.drawArraysInstanced(gl.TRIANGLE_STRIP,0,4,r.n)}})});
    gl.readPixels(0,0,3,3,gl.RGBA,gl.UNSIGNED_BYTE,got);gl.bindFramebuffer(gl.FRAMEBUFFER,null);
    const far=i=>got[i*4+3]?(got[i*4]/255+got[i*4+1]/65025+got[i*4+2]/16581375)*16384:0;let d=far(4);if(!d)for(let i=0;i<9;i++){const k=far(i);if(k&&(!d||k<d))d=k}
    if(!d)return null;const r=line(x,y,c);return r.d.map((v,i)=>eye[i]+v*d);
  }
  const line=(x,y,c=aim())=>{const b=cv.getBoundingClientRect(),X=((x-b.left)/b.width*2-1)/lens[0],Y=(1-(y-b.top)/b.height*2)/lens[1],d=[0,1,2].map(i=>c.f[i]+c.rt[i]*X+c.up[i]*Y),l=Math.hypot(...d);return{d:d.map(v=>v/l)}};
  const floor=()=>scene&&scene.ground!=null?scene.ground+1:0;
  // under is what a finger holds on to: the block there, or the ground beyond the edge, or failing that a spot in mid-air.
  const under=(x,y)=>{const p=feelAt(x,y);if(p)return{p,held:true};const {d}=line(x,y),t=(floor()-eye[1])/d[1];if(d[1]<-.03&&t>0&&t<far()*1.5)return{p:eye.map((v,i)=>v+d[i]*t),held:true};return{p:eye.map((v,i)=>v+d[i]*dist),held:false}};
  const stand=e=>{const c=aim();look=e.map((v,i)=>v+c.f[i]*dist)}; // put the eye somewhere, looking the same way
  const kept=()=>{const m=far(),e=eye,c=[Math.max(-m,Math.min(size[0]+m,e[0])),Math.max(-30,Math.min(size[1]+m,e[1])),Math.max(-m,Math.min(size[2]+m,e[2]))];if(c.some((v,i)=>v!==e[i])){stand(c);aim()}};
  // turnBy turns the camera, keeping one place still on the screen.
  function turnBy(p,a,b){
    const c=aim(),v=p.map((n,i)=>n-eye[i]),at=[c.rt,c.up,c.f].map(k=>k[0]*v[0]+k[1]*v[1]+k[2]*v[2]);yaw+=a;pitch=Math.max(-.2,Math.min(1.55,pitch+b));
    const n=aim(),e=p.map((w,i)=>w-n.rt[i]*at[0]-n.up[i]*at[1]-n.f[i]*at[2]);look=e.map((w,i)=>w+n.f[i]*dist);aim();kept();
  }
  // zoomAt goes towards a place, or away from it. Right up close it keeps moving, so you can go in through a door.
  function zoomAt(g,x,y,k){
    aim();const {d}=line(x,y),a=Math.hypot(...g.p.map((v,i)=>v-eye[i])),go=(1-k)*Math.max(a,2.5),e=eye.map((v,i)=>v+d[i]*go);if(k>1&&Math.hypot(e[0]-size[0]/2,e[1],e[2]-size[2]/2)>far()*1.6)return;
    dist=Math.max(2.5,Math.min(far(),dist*k));stand(e);aim();kept();if(k<1&&a-go<.8)Object.assign(g,under(x,y));moving=performance.now();remark();
  }
  // slideTo drags the land, so that what was under the fingers stays under them. It never goes up or down.
  function slideTo(g,x,y,dx,dy){
    const c=aim(),{d}=line(x,y),t=(g.p[1]-eye[1])/d[1],a=Math.hypot(...g.p.map((v,i)=>v-eye[i]));let m;
    if(g.held&&Math.abs(d[1])>.1&&t>0&&t<a*2.5)m=[g.p[0]-eye[0]-d[0]*t,g.p[2]-eye[2]-d[2]*t];
    else{const k=2*Math.max(3,Math.min(a,dist*2))/(lens[0]*Math.max(1,cv.clientWidth)),f=[-Math.sin(yaw),-Math.cos(yaw)],s=Math.max(.3,Math.abs(Math.sin(pitch)));m=[(-c.rt[0]*dx+f[0]*dy/s)*k,(-c.rt[2]*dx+f[1]*dy/s)*k]}
    const l=Math.hypot(...m),most=Math.max(4,a*.6);if(l>most)m=m.map(v=>v*most/l);look=[look[0]+m[0],look[1],look[2]+m[1]];aim();kept();
  }

  // ---- moving smoothly from one view to another
  const view=()=>({look:[...look],dist,yaw,pitch});
  const views=[]; // where you were before each jump
  function remember(){const v=view(),l=views[views.length-1];if(l&&Math.abs(l.yaw-v.yaw)+Math.abs(l.pitch-v.pitch)<.02&&Math.hypot(...l.look.map((n,i)=>n-v.look[i]))<1&&Math.abs(l.dist/v.dist-1)<.03)return;views.push(v);if(views.length>20)views.shift()}
  function glide(v,ms=320){
    const a=view(),t0=performance.now(),still=matchMedia('(prefers-reduced-motion:reduce)').matches,id=++fly;let turn=(v.yaw??a.yaw)-a.yaw;turn-=Math.round(turn/(2*Math.PI))*2*Math.PI;
    const step=()=>{if(id!==fly||!alive)return;const k=still?1:Math.min(1,(performance.now()-t0)/ms),e=k*k*(3-2*k);look=a.look.map((n,i)=>n+((v.look||a.look)[i]-n)*e);dist=a.dist*((v.dist||a.dist)/a.dist)**e;yaw=a.yaw+turn*e;pitch=a.pitch+((v.pitch??a.pitch)-a.pitch)*e;moving=performance.now();draw();if(k<1)requestAnimationFrame(step);else{remark();draw()}};step();
  }
  function go(p,d,quiet){if(walk)leave();if(!quiet)remember();glide({look:p.map(v=>v+.5),dist:d||dist},260)}
  // from shows the whole thing from above or from one side. Each side is named for where you'd be standing.
  function from(where){
    if(walk)leave();remember();const was=view();home();const all=view();Object.assign(all,{above:{pitch:1.55,yaw:0},south:{yaw:0,pitch:.32},east:{yaw:Math.PI/2,pitch:.32},north:{yaw:Math.PI,pitch:.32},west:{yaw:-Math.PI/2,pitch:.32},all:{}}[where]||{});
    look=was.look;dist=was.dist;yaw=was.yaw;pitch=was.pitch;glide(all,420);
  }
  function goBack(){if(walk)leave();const v=views.pop();if(!v)return false;glide(v,380);return true}

  // ---- walking about. The engine says what's solid, and everything else here is a small person with legs.
  const plots=new Map(),TALL=3.6,EYE=3.24; // in half blocks
  const plot=(x,z)=>{const X=Math.floor(x/32),Z=Math.floor(z/32),k=X+','+Z;let p=plots.get(k);if(!p){p={};plots.set(k,p);if(scene&&scene.footing)scene.footing(X*32,Z*32).then(r=>{p.l=r.solid;p.top=r.top;if(walk)draw()}).catch(()=>plots.delete(k))}return p};
  const column=(x,z)=>{x=Math.floor(x);z=Math.floor(z);if(x<0||z<0||x>=size[0]||z>=size[2])return[0,floor()*2];const p=plot(x,z);if(!p.l)return null;const c=p.l[(z-Math.floor(z/32)*32)*32+x-Math.floor(x/32)*32];return c.length||!scene.grass?c:[0,floor()*2]};
  const corners=(x,z)=>[[-.28,-.28],[.28,-.28],[-.28,.28],[.28,.28]].map(([a,b])=>column(x+a,z+b));
  // rest is the height somebody with feet at h, in half blocks, would have at a spot, or null if it's a wall
  const rest1=(x,z,h)=>{const l=corners(x,z);if(l.some(c=>!c))return h;let t=-1;for(const c of l)for(let i=0;i<c.length;i+=2)if(c[i+1]<=h+2.05)t=Math.max(t,c[i+1]);if(t<0)t=h;const at=Math.max(t,Math.min(h,t+.01));for(const c of l)for(let i=0;i<c.length;i+=2)if(c[i]<at+TALL&&c[i+1]>at+.01)return null;return t};
  function enter(at){ // step into the picture, at a place or at whatever is in the middle of the screen
    if(!scene||walk)return false;remember();const b=cv.getBoundingClientRect(),g=at?{p:[at[0]+.5,at[1]+1,at[2]+.5]}:under(b.left+b.width/2,b.top+b.height/2),x=Math.max(.5,Math.min(size[0]-.5,g.p[0])),z=Math.max(.5,Math.min(size[2]-.5,g.p[2]));
    ++fly;walk={x,z,feet:(g.p[1]+.02)*2,fly:false,mx:0,my:0,up:0,last:0,wait:true,bob:0};setMark(null);dist=2.5;pitch=.06;
    const ready=()=>{if(!walk||!alive)return;const l=corners(walk.x,walk.z);if(l.some(c=>!c)){setTimeout(ready,40);return}
      if(!at){const X=Math.floor(walk.x),Z=Math.floor(walk.z),p=plot(X,Z),t=p.top&&p.top[(Z-Math.floor(Z/32)*32)*32+X-Math.floor(X/32)*32];if(t&&walk.feet>t+1)walk.feet=t} // under the trees, not on top of them
      let best=null,far=1e9;for(let r=0;r<7&&best===null;r++)for(let a=0;a<(r?12:1);a++){const X=walk.x+Math.cos(a*.5236)*r,Z=walk.z+Math.sin(a*.5236)*r;for(const c of corners(X,Z)){if(!c)continue;for(let i=1;i<c.length;i+=2){const h=rest1(X,Z,c[i]);if(h!==null&&Math.abs(h-walk.feet)<far){far=Math.abs(h-walk.feet);best=[X,Z,h]}}}}
      if(best){walk.x=best[0];walk.z=best[1];walk.feet=best[2]}walk.wait=false;place();draw();if(api.onwalk)api.onwalk(true)};
    place();ready();draw();return true;
  }
  function place(){dist=2.5;stand([walk.x,(walk.feet+EYE)/2,walk.z]);aim()}
  function leave(){if(!walk)return;const w=walk;walk=null;const v=views[views.length-1]||{};look=[w.x,w.feet/2+1,w.z];pitch=Math.max(.72,Math.min(1.2,v.pitch||0));dist=Math.max(48,Math.min(95,v.dist||0));aim();draw();if(api.onwalk)api.onwalk(false)}
  function steer(mx,my){if(!walk)return;walk.mx=mx;walk.my=my;tread()}
  function rise(v){if(!walk)return;walk.up=v;if(v>0)walk.fly=true;tread()}
  let treading=0;
  function tread(){if(treading||!walk)return;walk.last=performance.now();treading=requestAnimationFrame(pace1)}
  function pace1(){
    treading=0;if(!walk||!alive)return;const now=performance.now(),dt=Math.min(.06,(now-walk.last)/1000);walk.last=now;if(walk.wait){treading=requestAnimationFrame(pace1);return}
    const m=Math.min(1,Math.hypot(walk.mx,walk.my)),v=(walk.fly?4+10*m*m:2+3.6*m)*dt,s=Math.sin(yaw),c=Math.cos(yaw),dx=(walk.mx*c-walk.my*s)*v,dz=(-walk.mx*s-walk.my*c)*v;
    const step=(x,z)=>{const h=walk.fly?(rest1(x,z,walk.feet)===null&&walk.up<=0?null:walk.feet):rest1(x,z,walk.feet);if(h===null)return false;walk.x=x;walk.z=z;return true},n=Math.ceil(Math.hypot(dx,dz)/.25)||0;
    for(let i=0;i<n;i++)if(!step(walk.x+dx/n,walk.z+dz/n))step(walk.x+dx/n,walk.z)||step(walk.x,walk.z+dz/n);
    walk.x=Math.max(-20,Math.min(size[0]+20,walk.x));walk.z=Math.max(-20,Math.min(size[2]+20,walk.z));
    const t=rest1(walk.x,walk.z,walk.feet);let busy=n>0;
    if(walk.fly){if(walk.up){walk.feet=Math.max(-2,Math.min((size[1]+60)*2,walk.feet+walk.up*dt*14));busy=true;if(walk.up<0&&t!==null&&walk.feet<=t){walk.feet=t;walk.fly=false;if(api.onwalk)api.onwalk(true)}}}
    else if(t!==null){const d=t-walk.feet;if(Math.abs(d)>.02){walk.feet+=d>0?Math.min(d,dt*13):Math.max(d,-dt*26);busy=true}else walk.feet=t}
    place();moving=now;draw();if(busy||walk.mx||walk.my||walk.up)treading=requestAnimationFrame(pace1);
  }

  // ---- fingers
  const ps=new Map();let last=null,start=null,tapped=0,grab=null;
  const mid=()=>{const a=[...ps.values()];return a.length>1?{x:(a[0].x+a[1].x)/2,y:(a[0].y+a[1].y)/2,d:Math.hypot(a[0].x-a[1].x,a[0].y-a[1].y)}:{x:a[0].x,y:a[0].y,d:0}};
  const zoomTo=d=>{dist=Math.max(2.5,Math.min(far(),d));moving=performance.now();remark()};
  cv.style.touchAction='none';
  const grip=()=>{grab=null;last=ps.size?mid():null};
  cv.addEventListener('pointerdown',e=>{try{cv.setPointerCapture(e.pointerId)}catch(x){}fly++;ps.set(e.pointerId,{x:e.clientX,y:e.clientY});grip();start=ps.size===1&&e.button===0?{x:e.clientX,y:e.clientY,t:performance.now(),far:0}:null});
  cv.addEventListener('pointermove',e=>{if(!ps.has(e.pointerId))return;ps.set(e.pointerId,{x:e.clientX,y:e.clientY});const m=mid(),dx=m.x-last.x,dy=m.y-last.y;
    if(start){start.far=Math.max(start.far,Math.hypot(e.clientX-start.x,e.clientY-start.y));if(start.far<7)return}
    if(walk){if(ps.size===1){yaw+=dx*.0052;pitch=Math.max(-1.45,Math.min(1.45,pitch-dy*.0046));place()}}
    else{const slide=ps.size>1||e.buttons===2||e.shiftKey;if(!grab||grab.slide!==slide)grab=Object.assign(under(last.x,last.y),{slide});
      if(slide){if(ps.size>1&&last.d>12&&m.d>12)zoomAt(grab,m.x,m.y,last.d/m.d);slideTo(grab,m.x,m.y,dx,dy)}else turnBy(grab.p,-dx*.008,dy*.007)}
    last=m;moving=performance.now();draw()});
  const end=e=>{if(!ps.delete(e.pointerId))return;grip();
    if(start&&e.type==='pointerup'&&start.far<7&&performance.now()-start.t<450&&api.ontap&&!walk){const twice=performance.now()-tapped<330;tapped=twice?0:performance.now();if(twice){const g=under(start.x,start.y);if(g.held)go(g.p.map(v=>v-.5),Math.max(10,Math.min(dist,Math.hypot(...g.p.map((v,i)=>v-eye[i])))*.45))}else api.ontap(ray(start.x,start.y),false)}start=null};
  cv.addEventListener('pointerup',end);cv.addEventListener('pointercancel',end);
  let roll=null;cv.addEventListener('wheel',e=>{e.preventDefault();if(walk)return;if(!roll||performance.now()-roll.t>260||Math.hypot(roll.x-e.clientX,roll.y-e.clientY)>6)roll=Object.assign(under(e.clientX,e.clientY),{x:e.clientX,y:e.clientY});roll.t=performance.now();zoomAt(roll,e.clientX,e.clientY,Math.exp(Math.max(-90,Math.min(90,e.deltaY))*.0022));draw()},{passive:false});
  cv.addEventListener('contextmenu',e=>e.preventDefault());
  new ResizeObserver(draw).observe(cv);
  cv.addEventListener('webglcontextlost',e=>{e.preventDefault();alive=false;if(cv.onlost)cv.onlost()});
  const api={open,load,home,draw,frame,ontap:null,onwalk:null,mark:setMark,go,slice,from,back:goBack,enter,leave,steer,rise,remember,zoomTo,feelAt,get view(){return view()},set view(v){if(walk)leave();Object.assign({},v);look=[...v.look];dist=v.dist;yaw=v.yaw;pitch=v.pitch;aim();draw();plan()},get behind(){return views.length},get walking(){return walk&&{x:walk.x,y:walk.feet/2,z:walk.z,fly:walk.fly,wait:walk.wait}},turn(a,b){yaw=a;if(b!=null)pitch=b;aim();draw()},zoom(k){dist*=k;aim();draw()},clear(){gen++;busy=0;wipe(tiles);wipe(old);tiles=old=[];scene=null;draw()},
    free(){gen++;clearTimeout(cutter);clearTimeout(rest);const x=gl.getExtension('WEBGL_lose_context');alive=false;clearTimeout(clock);if(x)x.loseContext()},get size(){return size},get whole(){return!!(scene&&scene.whole)},get empty(){return!tiles.some(t=>t.lod.some(p=>p&&p.n))},get dist(){return dist},get soft(){return soft},
    get state(){return{shown,tiles:tiles.map(t=>[t.x,t.z,t.want,t.lod.map(p=>p?p.n:0)]),busy,settled:!busy&&tiles.every(t=>t.lod[t.want])}}};
  return api;
}
