// A player's character, turning in the round. The engine works out the triangles and the picture that goes on them; this
// draws them, lets a finger turn them, and moves the arms a little so nobody looks like a statue.
function Person(cv){
  const gl=cv.getContext('webgl',{antialias:true,alpha:true,premultipliedAlpha:true,preserveDrawingBuffer:!!cv.dataset.keep});if(!gl)return null;
  const vs=`attribute vec3 p;attribute vec3 n;attribute vec2 t;attribute float l;uniform mat4 m;uniform mat3 r;uniform vec3 piv[6];uniform vec3 ang[6];varying vec2 u;varying vec3 q;varying vec3 w;varying float g;
  vec3 spin(vec3 a,vec3 e){float c=cos(e.x),s=sin(e.x);a=vec3(a.x,a.y*c-a.z*s,a.y*s+a.z*c);c=cos(e.z);s=sin(e.z);a=vec3(a.x*c-a.y*s,a.x*s+a.y*c,a.z);c=cos(e.y);s=sin(e.y);return vec3(a.x*c+a.z*s,a.y,-a.x*s+a.z*c);}
  void main(){float k=mod(l,8.);vec3 e=vec3(0),v=vec3(0);for(int i=0;i<6;i++)if(abs(float(i)-k)<.5){e=ang[i];v=piv[i];}
    vec3 a=spin(p-v,e)+v;q=r*spin(n,e);w=a;u=t;g=step(7.5,l);gl_Position=m*vec4(a,1);}`;
  const fs=`precision mediump float;uniform sampler2D s;uniform float time;varying vec2 u;varying vec3 q;varying vec3 w;varying float g;
  void main(){vec4 c=texture2D(s,u);if(c.a<.4)discard;vec3 n=normalize(q);float d=max(0.,dot(n,vec3(-.36,.62,.70)));float f=.58+.5*d+.10*max(0.,-n.x);
    vec3 o=c.rgb*f*vec3(1.03,1.,.96);
    if(g>.5){float a=sin((w.x+w.y*.8+w.z)*.55+time*1.7)*.5+.5,b=sin((w.x*.7-w.y*.6)*.9-time*1.1)*.5+.5;o+=vec3(.36,.14,.62)*(pow(a,8.)*.42+pow(b,10.)*.3);}
    gl_FragColor=vec4(o,1.);}`;
  const sh=(t,s)=>{const x=gl.createShader(t);gl.shaderSource(x,s);gl.compileShader(x);if(!gl.getShaderParameter(x,gl.COMPILE_STATUS))throw Error(gl.getShaderInfoLog(x));return x};
  const pr=gl.createProgram();gl.attachShader(pr,sh(gl.VERTEX_SHADER,vs));gl.attachShader(pr,sh(gl.FRAGMENT_SHADER,fs));gl.linkProgram(pr);if(!gl.getProgramParameter(pr,gl.LINK_STATUS))throw Error(gl.getProgramInfoLog(pr));gl.useProgram(pr);
  const U=n=>gl.getUniformLocation(pr,n),um=U('m'),ur=U('r'),up=U('piv'),ua=U('ang'),ut=U('time'),A=n=>gl.getAttribLocation(pr,n),ap=A('p'),an=A('n'),at=A('t'),al=A('l');
  let n=0,yaw=-.5,pitch=.12,on=true,held=false,vb=null,lb=null,tex=null,spin=0,drag=null,idle=performance.now(),t0=performance.now(),want='';
  const still=matchMedia('(prefers-reduced-motion:reduce)').matches;
  function show(shape,img){
    n=shape.l.length;held=shape.held;for(const b of[vb,lb])if(b)gl.deleteBuffer(b);if(tex)gl.deleteTexture(tex);
    vb=gl.createBuffer();gl.bindBuffer(gl.ARRAY_BUFFER,vb);gl.bufferData(gl.ARRAY_BUFFER,new Float32Array(shape.v),gl.STATIC_DRAW);
    for(const[a,k,o]of[[ap,3,0],[an,3,12],[at,2,24]]){gl.enableVertexAttribArray(a);gl.vertexAttribPointer(a,k,gl.FLOAT,false,32,o)}
    lb=gl.createBuffer();gl.bindBuffer(gl.ARRAY_BUFFER,lb);gl.bufferData(gl.ARRAY_BUFFER,new Float32Array(shape.l),gl.STATIC_DRAW);gl.enableVertexAttribArray(al);gl.vertexAttribPointer(al,1,gl.FLOAT,false,0,0);
    tex=gl.createTexture();gl.bindTexture(gl.TEXTURE_2D,tex);gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL,false);gl.texImage2D(gl.TEXTURE_2D,0,gl.RGBA,gl.RGBA,gl.UNSIGNED_BYTE,img);
    for(const[k,v]of[[gl.TEXTURE_MIN_FILTER,gl.NEAREST],[gl.TEXTURE_MAG_FILTER,gl.NEAREST],[gl.TEXTURE_WRAP_S,gl.CLAMP_TO_EDGE],[gl.TEXTURE_WRAP_T,gl.CLAMP_TO_EDGE]])gl.texParameteri(gl.TEXTURE_2D,k,v);
    gl.uniform3fv(up,new Float32Array(shape.pivot.flat()));wake();
  }
  // from shows a player. key changes when their looks do, so the same one isn't fetched twice.
  async function from(q,key){
    if(want===key)return;want=key;
    try{const[s,i]=await Promise.all([fetch('/w/player/shape?'+q).then(r=>r.ok?r.json():Promise.reject()),new Promise((ok,no)=>{const i=new Image();i.onload=()=>ok(i);i.onerror=no;i.src='/w/player/skin.png?'+q})]);if(want===key&&on)show(s,i)}catch(e){if(want===key)want=''}
  }
  const mul=(a,b)=>{const o=new Float32Array(16);for(let i=0;i<4;i++)for(let j=0;j<4;j++)for(let k=0;k<4;k++)o[j*4+i]+=a[k*4+i]*b[j*4+k];return o};
  function frame(){
    spin=0;if(!on||!n)return;const r=Math.min(2.5,devicePixelRatio||1),W=Math.max(1,cv.clientWidth*r|0),H=Math.max(1,cv.clientHeight*r|0);if(cv.width!==W||cv.height!==H){cv.width=W;cv.height=H}
    const now=performance.now(),s=(now-t0)/1000;if(!drag&&!still&&now-idle>2600)yaw+=.0035;
    gl.viewport(0,0,W,H);gl.clearColor(0,0,0,0);gl.clear(gl.COLOR_BUFFER_BIT|gl.DEPTH_BUFFER_BIT);gl.enable(gl.DEPTH_TEST);
    const cy=Math.cos(yaw),sy=Math.sin(yaw),cp=Math.cos(pitch),sp=Math.sin(pitch),D=72,mid=16.5,t=1/Math.tan(.27),fit=Math.min(.97,W/H/.64);
    const V=[cy,sy*sp,-sy*cp,0,0,cp,sp,0,sy,-cy*sp,cy*cp,0,0,-mid*cp,-mid*sp-D,1],P=[t*H/W*fit,0,0,0,0,t*fit,0,0,0,0,-(200+10)/(200-10),-1,0,0,-2*200*10/(200-10),0];
    gl.uniformMatrix4fv(um,false,mul(P,V));gl.uniformMatrix3fv(ur,false,new Float32Array([cy,sy*sp,-sy*cp,0,cp,sp,sy,-cy*sp,cy*cp]));
    const a=still?0:Math.sin(s*1.5)*.045,b=still?0:Math.sin(s*1.1+1)*.03;
    gl.uniform3fv(ua,new Float32Array([0,0,0, b*.6,b*1.4,0, held?-.34+a*.6:a,0,-.05-Math.abs(b), -a,0,.05+Math.abs(b), 0,0,0, 0,0,0]));gl.uniform1f(ut,still?0:s);
    gl.drawArrays(gl.TRIANGLES,0,n);if(!still)wake();
  }
  const wake=()=>{if(!spin&&on)spin=requestAnimationFrame(frame)};
  cv.style.touchAction='pan-y';
  cv.addEventListener('pointerdown',e=>{drag={x:e.clientX,y:e.clientY};try{cv.setPointerCapture(e.pointerId)}catch(x){}});
  cv.addEventListener('pointermove',e=>{if(!drag)return;yaw+=(e.clientX-drag.x)*.012;pitch=Math.max(-.3,Math.min(.7,pitch+(e.clientY-drag.y)*.004));drag={x:e.clientX,y:e.clientY};idle=performance.now();wake()});
  const up1=()=>{drag=null;idle=performance.now()};cv.addEventListener('pointerup',up1);cv.addEventListener('pointercancel',up1);
  new ResizeObserver(wake).observe(cv);
  return{show,from,turn(a,b){yaw=a;if(b!=null)pitch=b;idle=performance.now()+1e9;wake()},free(){on=false;const x=gl.getExtension('WEBGL_lose_context');if(x)x.loseContext()},get ready(){return n>0},draw:frame};
}
