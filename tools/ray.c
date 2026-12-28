// Path-ish voxel renderer for Brambledown previews: sun, sky bounce, lamplight, leaves with gaps, plants, water.
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <math.h>
#include <stdint.h>
typedef struct{float x,y,z;}V;
#define VV(a,b,c) ((V){a,b,c})
static inline V A(V a,V b){return VV(a.x+b.x,a.y+b.y,a.z+b.z);} static inline V S(V a,float k){return VV(a.x*k,a.y*k,a.z*k);} static inline V M(V a,V b){return VV(a.x*b.x,a.y*b.y,a.z*b.z);}
static inline float D(V a,V b){return a.x*b.x+a.y*b.y+a.z*b.z;} static inline V N(V a){return S(a,1/sqrtf(D(a,a)));} static inline V X_(V a,V b){return VV(a.y*b.z-a.z*b.y,a.z*b.x-a.x*b.z,a.x*b.y-a.y*b.x);}
static inline V L_(V a,V b,float t){return A(S(a,1-t),S(b,t));}
typedef struct{float c[3],c2[3];int pat,kind,nb,emit,ax,sty;float hgt;float b[12][6];}P; // kind 0 air 1 cube 2 boxes 3 plant 4 water 5 glass 6 leaves
static P*pl;static int np,nx,ny,nz;static uint16_t*g;static uint8_t*df,*bl;static int c0[3],c1[3];static int night,clipd;
#define I(x,y,z) (((size_t)(x)*ny+(y))*nz+(z))
static inline uint32_t h3(int x,int y,int z){uint32_t h=x*374761393u+y*668265263u+z*2147483647u;h=(h^(h>>13))*1274126177u;return h^(h>>16);}
static inline float hf(int x,int y,int z){return (h3(x,y,z)&0xffff)/65535.f;}
typedef struct{float t;int id,x,y,z,f;V p,n;float u,v;}H;
static const V FN[6]={{-1,0,0},{1,0,0},{0,-1,0},{0,1,0},{0,0,-1},{0,0,1}};
static int plant(P*q,int x,int y,int z,float u,float v,V*col){ // u,v 0..1 on a crossed sheet
  int a=(int)(u*16),b=(int)(v*16);float s=hf(a+x*17,z*13,q->sty);int st=q->sty;
  V c=VV(q->c[0],q->c[1],q->c[2]),c2=VV(q->c2[0],q->c2[1],q->c2[2]);
  if(st==0){float h=q->hgt*(.45f+.6f*s);if((a+(x&1))%2==0&&s<.35f)return 0;if(v>h)return 0;*col=S(c,.72f+.5f*v+.15f*s);return 1;}
  if(st==1){float dx=a-7.5f,dy=b-q->hgt*13;if(dx*dx+dy*dy<7.5f){*col=S(c2,.88f+.22f*hf(a,b,3));if(dx*dx+dy*dy<1.2f)*col=S(*col,.85f);return 1;}if((a==7||a==8)&&v<q->hgt*.8f){*col=S(c,.8f);return 1;}if(b<5&&(a==5||a==10||(a==6&&b<3)||(a==9&&b<4))){*col=S(c,.95f);return 1;}return 0;}
  if(st==2){float dx=(a-7.5f)/8.f,dy=(b-q->hgt*7)/(q->hgt*9);if(dx*dx+dy*dy>1.f||hf(a+x,b+y*16,z+7)<.30f)return 0;float k=hf(a*3+x,b*5,z);*col=(k>.86f)?c2:S(c,.65f+.55f*v+.2f*k);return 1;}
  if(st==3){if(v>q->hgt)return 0;if((a/2+(b/9))%2)return 0;*col=v>q->hgt-.42f?S(c2,.85f+.3f*s):S(c,.8f+.3f*v);return 1;}            // wheat, reeds
  if(st==4){int k=(a+16*(x&1))%5;float h=q->hgt*(.6f+.5f*s);if(k>2||v>h)return 0;*col=S(c,.7f+.6f*v);return 1;}  // leafy crops
  return 0;}
static int boxhit(const float*b,V o,V i,float t0,float t1,float*t,int*f){float lo=-1e9,hi=1e9;int ff=0;const float*O=&o.x,*J=&i.x;
  for(int k=0;k<3;k++){float a=(b[k]-O[k])*J[k],c=(b[k+3]-O[k])*J[k];int e=2*k;if(a>c){float q=a;a=c;c=q;e++;}if(a>lo){lo=a;ff=e;}if(c<hi)hi=c;}
  if(hi<lo||lo<t0-1e-4f||lo>t1+1e-3f)return 0;*t=lo;*f=ff;return 1;}
static void faceuv(H*h){V p=h->p;if(h->f<2){h->u=p.z;h->v=p.y;}else if(h->f<4){h->u=p.x;h->v=p.z;}else{h->u=p.x;h->v=p.y;}}
static V plcol;
static __thread V tcol;
// flags: 1 pass water, 2 shadow ray (pass glass)
static int trace(V o,V d,float tmax,H*h,int fl){
  V i=VV(1/(fabsf(d.x)<1e-8f?1e-8f:d.x),1/(fabsf(d.y)<1e-8f?1e-8f:d.y),1/(fabsf(d.z)<1e-8f?1e-8f:d.z));float t0=0,t1=tmax;int ef=-1;const float*O=&o.x,*J=&i.x,*DD=&d.x;
  for(int k=0;k<3;k++){float a=(c0[k]-O[k])*J[k],b=(c1[k]-O[k])*J[k];int f=2*k;if(a>b){float q=a;a=b;b=q;f++;}if(a>t0){t0=a;ef=f;}if(b<t1)t1=b;}
  if(t0>=t1)return 0;float te=t0;int face=ef;int c[3];for(int k=0;k<3;k++){c[k]=(int)floorf(O[k]+DD[k]*(te+1e-4f));if(c[k]<c0[k])c[k]=c0[k];if(c[k]>=c1[k])c[k]=c1[k]-1;}
  int s[3];float dt[3],tn[3];for(int k=0;k<3;k++){s[k]=J[k]>0?1:-1;dt[k]=fabsf(J[k]);tn[k]=((s[k]>0?c[k]+1:c[k])-O[k])*J[k];}
  for(int it=0;it<4000;it++){size_t ix=I(c[0],c[1],c[2]);int id=g[ix];
    if(!id){int R=df[ix];if(R>2){R--;float te2=1e9;int k0=0;for(int k=0;k<3;k++){float e=((s[k]>0?c[k]+R:c[k]-R+1)-O[k])*J[k];if(e<te2){te2=e;k0=k;}}
        if(te2>=t1)return 0;te=te2;face=s[k0]>0?2*k0:2*k0+1;for(int k=0;k<3;k++){if(k==k0)c[k]+=s[k]*R;else{int q=(int)floorf(O[k]+DD[k]*te);int l=c[k]-R+1,m=c[k]+R-1;c[k]=q<l?l:q>m?m:q;}if(c[k]<c0[k]||c[k]>=c1[k])return 0;tn[k]=((s[k]>0?c[k]+1:c[k])-O[k])*J[k];}continue;}}
    else{P*q=pl+id;float ex=fminf(tn[0],fminf(tn[1],tn[2]));int hit=0;
      if(q->kind==1){hit=1;h->t=te;h->f=face<0?3:face;}
      else if(q->kind==6){int f=face<0?3:face;V p=A(o,S(d,te));float u=f<2?p.z:p.x,v=f==2||f==3?p.z:p.y;int a=(int)floorf(u*8),b=(int)floorf(v*8);if(hf(a,b,f/2+c[0]*7*(f<2)+c[1]*3*(f/2==1)+c[2]*11*(f>3))>((fl&2)?.34f:.17f)){hit=1;h->t=te;h->f=f;}}
      else if(q->kind==4){if(!(fl&1)){V p=A(o,S(d,te));int up=c[1]+1<ny&&pl[g[I(c[0],c[1]+1,c[2])]].kind==4;float top=c[1]+(up?1.f:.875f);
          if(p.y<=top+1e-4f){hit=1;h->t=te;h->f=face<0?3:face;}else{float t2=(top-o.y)*i.y;if(t2<ex&&t2>te){hit=1;h->t=t2;h->f=3;}}}}
      else if(q->kind==3&&(fl&8)){}
      else if(q->kind==3){float best=1e9;V lo=VV(o.x-c[0]-.5f,o.y-c[1],o.z-c[2]-.5f);float jx=0,jz=0;if(q->ax){jx=(hf(c[0],3,c[2])-.5f)*.4f;jz=(hf(c[0],5,c[2])-.5f)*.4f;}lo.x-=jx;lo.z-=jz;
        for(int k=0;k<2;k++){float nn=k?d.x+d.z:d.x-d.z;if(fabsf(nn)<1e-6f)continue;float t2=-(k?lo.x+lo.z:lo.x-lo.z)/nn;if(t2<te-1e-4f||t2>ex+1e-4f||t2>best)continue;float u=lo.x+d.x*t2+.5f,v=lo.y+d.y*t2;if(u<0||u>=1||v<0||v>=1)continue;V cc;if(plant(q,c[0],c[1]*0,c[2],u,v,&cc)){best=t2;tcol=S(cc,.74f);}}
        if(best<1e8){hit=1;h->t=best;h->f=3;}}
      else if((q->kind==5||q->kind==7)&&(fl&2)){}
      else{float best=1e9;int bf=0;V lo=VV(o.x-c[0],o.y-c[1],o.z-c[2]);for(int k=0;k<q->nb;k++){float t2;int f;if(boxhit(q->b[k],lo,i,te,ex,&t2,&f)&&t2<best){best=t2;bf=f;}}if(best<1e8){hit=1;h->t=best;h->f=bf;}}
      if(hit){if(h->t>t1)return 0;h->id=id;h->x=c[0];h->y=c[1];h->z=c[2];h->p=A(o,S(d,h->t));h->n=FN[h->f];return 1;}}
    int k=tn[0]<=tn[1]?(tn[0]<=tn[2]?0:2):(tn[1]<=tn[2]?1:2);te=tn[k];if(te>t1)return 0;c[k]+=s[k];tn[k]+=dt[k];face=s[k]>0?2*k:2*k+1;if(c[k]<c0[k]||c[k]>=c1[k])return 0;}
  return 0;}
static V tex(P*q,H*h){if(q->kind==3)return tcol;faceuv(h);float u=h->u,w=h->v;int f=h->f;V c=VV(q->c[0],q->c[1],q->c[2]),c2=VV(q->c2[0],q->c2[1],q->c2[2]);
  int a=(int)floorf(u*16+1e-3f),b=(int)floorf(w*16+1e-3f);int A0=a&15,B0=b&15;float n=hf(a,b,h->id*3+f/2);float m=1,vn=hf(h->x,h->y,h->z);
  int side=f<2||f>3;
  switch(q->pat){
  case 0:m=.92f+.16f*n;break;
  case 1:{int r=B0/4,o=(r&1)*4;int e=(A0+o)&7;if((B0&3)==0||e==0){c=c2;m=.95f+.1f*n;}else m=.90f+.12f*hf((a+o)>>3,b>>2,f)+.08f*n;break;}
  case 2:{int r=b>>2;m=.90f+.14f*hf(a>>2,b,r+h->id)+.08f*hf(r,h->x+h->z,7);if((B0&3)==0)m*=.74f;if(A0==((r*7)&15)&&(B0&3))m*=.82f;break;}
  case 3:{int ax=q->ax;int end=(ax==0&&f<2)||(ax==1&&!side)||(ax==2&&f>3);if(end){float dx=A0-7.5f,dy=B0-7.5f;float r=fmaxf(fabsf(dx),fabsf(dy));c=r>6.6f?c:c2;m=(((int)r)&1)?.86f:1.f;m*=.95f+.1f*n;}else{int k=(ax==1)?a:(ax==0?(f<4&&f>1?b:b):(f<2?b:a));int l=(ax==1)?b:a;if(ax==2&&(f==2||f==3))k=a,l=b;if(ax==0&&(f==2||f==3))k=b,l=a;m=.80f+.34f*hf(k,l>>2,h->id);}break;}
  case 4:m=.62f+.62f*n;m*=.9f+.2f*vn;break;
  case 5:m=.97f+.06f*n;break;
  case 6:{float bd=9,b2=9;int bi=0;for(int k=0;k<9;k++){int gx=(a>>2)+k%3-1,gy=(b>>2)+k/3-1;float px=gx*4+4*hf(gx&3,gy&3,1),py=gy*4+4*hf(gx&3,gy&3,2);float dd=hypotf(a+.5f-px,b+.5f-py);if(dd<bd){b2=bd;bd=dd;bi=(gx&3)*4+(gy&3);}else if(dd<b2)b2=dd;}if(b2-bd<.75f){c=c2;}else m=.84f+.32f*hf(bi,3,1)+.06f*n;break;}
  case 7:if(f==3){m=.84f+.30f*n;m*=.93f+.14f*hf(h->x/3,h->z/3,2);}else if(f!=2&&B0>=13-(int)(3*hf(a,h->y,9))){m=.8f+.25f*n;}else{c=c2;m=.8f+.36f*n;}break;
  case 8:m=((B0&7)==0||(A0&7)==0)?.80f:.95f+.09f*n;break;
  case 9:{int k=q->ax==1?b:(f==2||f==3)?(q->ax==0?a:b):(q->ax==0&&f>3?a:q->ax==2&&f<2?a:b);m=.80f+.34f*hf(a,b,2);if((k&15)==4||(k&15)==11){c=c2;m=1;}break;}
  case 10:m=.95f+.1f*n;break;
  case 11:m=.76f+.46f*n;break;
  case 12:{m=.72f+.5f*hf(a>>1,b>>1,f)+.1f*n;break;}
  case 13:{int r=b>>2;int o=(r&1)*3;m=.78f+.30f*hf((a+o)/5,r,5)+.08f*n;if((B0&3)==0)m*=.70f;if((((a+o)%5)+5)%5==0)m*=.86f;break;}
  case 14:if(f==3){m=((A0/3)&1)?.80f:1.f;m*=.88f+.2f*n;}else{c=c2;m=.8f+.3f*n;}break;
  case 15:if(f==3)m=.82f+.30f*n;else{c=c2;m=.8f+.3f*n;}break;
  case 16:{int e=(A0==0||B0==0||A0==15||B0==15);m=e?.80f:.95f+.08f*n;break;}
  case 17:{m=(B0%4==0)?.7f:.95f+.1f*n;if(A0<2||A0>13)m*=.85f;break;} // barrel
  }
  m*=.96f+.08f*vn;return S(c,m);}
static void lamp(V p,float*b){float fx=p.x-.5f,fy=p.y-.5f,fz=p.z-.5f;int x=floorf(fx),y=floorf(fy),z=floorf(fz);fx-=x;fy-=y;fz-=z;float W=0,B=0;for(int k=0;k<8;k++){int a=x+(k&1),c=y+(k>>1&1),e=z+(k>>2&1);float w=((k&1)?fx:1-fx)*((k&2)?fy:1-fy)*((k&4)?fz:1-fz);if(w<1e-4f)continue;if(a<0||c<0||e<0||a>=nx||c>=ny||e>=nz){W+=w;continue;}size_t i=I(a,c,e);if(pl[g[i]].kind==1)continue;W+=w;B+=w*bl[i];}*b=W<1e-4f?0:B/W;}
static V sun,sunc,sky0,sky1;static float exposure;
static V skyc(V d,int cl){float t=d.y<0?0:d.y;V c=L_(sky1,sky0,1-powf(1-t,2.6f));float s=D(d,sun);
  if(!night){if(s>0)c=A(c,S(VV(1,.78f,.48f),.30f*powf(s,18)+(s>.9993f?3:0)));}
  else{if(s>.9990f)c=VV(.9f,.92f,1.f);else if(s>0)c=A(c,S(VV(.25f,.3f,.45f),.35f*powf(s,60)));int a=floorf(d.x*300),b=floorf(d.y*300),e=floorf(d.z*300);if(d.y>.05f&&hf(a,b,e)>.9982f)c=A(c,VV(.55f,.55f,.6f));}
  if(cl&&d.y>.04f){float k=1/d.y;float x=d.x*k*150,z=d.z*k*150;float m=0,aa=.5f;for(int o=0;o<3;o++){float sc=70>>o;float X=x/sc+40+o*9,Z=z/sc+17+o*5;int xi=floorf(X),zi=floorf(Z);float fx=X-xi,fz=Z-zi;fx=fx*fx*(3-2*fx);fz=fz*fz*(3-2*fz);float q=(hf(xi,o,zi)*(1-fx)+hf(xi+1,o,zi)*fx)*(1-fz)+(hf(xi,o,zi+1)*(1-fx)+hf(xi+1,o,zi+1)*fx)*fz;m+=aa*q;aa*=.5f;}
    float al=(m-.46f)*7;al=al<0?0:al>1?1:al;al*=.75f*fminf(1,(d.y-.04f)*6);V cc=night?VV(.05f,.06f,.10f):A(S(sunc,.42f),S(sky1,.5f));c=L_(c,cc,al);}
  return c;}
static inline uint32_t rs(uint32_t*s){*s^=*s<<13;*s^=*s>>17;*s^=*s<<5;return *s;} static inline float rf(uint32_t*s){return (rs(s)&0xffffff)/16777216.f;}
static float gp=4,ambx=0;static int cut;static __thread float opq; // cut: leave the sky out, for pictures that go on another background
static int mode,ns;static float fogd,skyk,lampk;
static V lit(H*h,V c,uint32_t*sd){P*q=pl+h->id;V n=h->n;V p=A(h->p,S(n,.003f));int pt=q->kind==3;
  if(q->emit&&q->pat==10){float e=night?2.2f:1.25f;return S(c,e);}
  V Lt=VV(0,0,0);float nl=pt?.80f:D(n,sun);if(nl>0&&mode!=2){V j=N(A(sun,VV((rf(sd)-.5f)*.05f,(rf(sd)-.5f)*.05f,(rf(sd)-.5f)*.05f)));H o;if(!trace(p,j,500,&o,3|(pt?8:0)))Lt=A(Lt,S(sunc,nl));}
  V am=VV(0,0,0);for(int k=0;k<ns;k++){float a=6.2832f*rf(sd),r2=rf(sd),r=sqrtf(r2),zz=sqrtf(1-r2);V t1=fabsf(n.y)>.5f?VV(1,0,0):VV(0,1,0),t2=X_(n,t1);V e=A(A(S(t1,r*cosf(a)),S(t2,r*sinf(a))),S(n,zz));H o;if(trace(p,e,mode==2?6:26,&o,1|(pt?8:0))){P*w=pl+o.id;float f=o.t/26;V bc=VV(w->c[0],w->c[1],w->c[2]);am=A(am,S(M(bc,A(S(sunc,.20f),S(sky1,.35f))),skyk*(.25f+.75f*f)));if(w->emit)am=A(am,S(VV(1,.62f,.28f),.25f*lampk));}else{V s=e.y>0?L_(sky1,sky0,e.y):S(sky1,.45f);am=A(am,S(s,skyk));}}
  Lt=A(Lt,S(am,1.f/ns));Lt=A(Lt,VV(ambx*(.8f+.2f*n.y+.1f*n.x),ambx*(.8f+.2f*n.y+.1f*n.x),ambx*.95f));float b;lamp(A(h->p,S(n,.5f)),&b);float bb=powf(b/15.f,1.9f);Lt=A(Lt,S(VV(1.f,.66f,.33f),lampk*bb));if(q->emit)Lt=A(Lt,VV(.5f,.4f,.25f));
  if(mode==2)Lt=A(S(Lt,.35f),VV(.62f,.62f,.62f));
  return M(c,Lt);}
static V shade(V o,V d,uint32_t*sd){V acc=VV(0,0,0),tr=VV(1,1,1);float T=0;opq=1;
  for(int it=0;it<8;it++){H h;int hit=trace(o,d,3000,&h,0);
    if(!hit&&cut){opq=1-(tr.x+tr.y+tr.z)/3;return acc;}
    if(!hit){V c;if(mode==2){c=VV(.93f,.92f,.88f);return A(acc,M(tr,c));}
      if(d.y<-1e-4f&&!clipd){float t=(gp-o.y)/d.y;if(t>0){V p=A(o,S(d,t));int a=floorf(p.x),b=floorf(p.z);V gc=S(VV(.128f,.284f,.050f),.9f+.2f*hf(a,1,b));c=M(gc,A(S(sunc,sun.y),S(sky1,.8f*skyk)));float f=1-expf(-(T+t)/fogd);c=L_(c,skyc(VV(d.x,.03f,d.z),0),f);return A(acc,M(tr,c));}}
      c=mode==4?VV(.97f,.97f,.95f):skyc(d,1);return A(acc,M(tr,c));}
    P*q=pl+h.id;V col;float al=1;
    if(q->kind==4){V w=VV(.10f,.27f,.33f);H u;V o2=A(h.p,S(d,.002f));V bot=VV(.05f,.12f,.14f);float dd=6;if(trace(o2,d,60,&u,1)){V tc=tex(pl+u.id,&u);bot=lit(&u,tc,sd);dd=u.t;}float k=expf(-dd*.42f);V am=A(S(sunc,.45f),S(sky1,.6f*skyk));float b;lamp(A(h.p,S(h.n,.5f)),&b);am=A(am,S(VV(1.f,.6f,.3f),lampk*powf(b/15,1.9f)*.6f));col=A(S(M(bot,VV(.72f,.92f,.95f)),k),S(M(w,am),1-k));
      if(h.f==3&&mode!=2){float wv=sinf(h.p.x*2.1f+h.p.z*.9f)*.012f,w2=cosf(h.p.z*2.7f-h.p.x*.7f)*.012f;V r=N(VV(d.x+wv,-d.y,d.z+w2));float f=.03f+.97f*powf(1-fabsf(d.y),5);H rh;V rc;if(trace(A(h.p,VV(0,.004f,0)),r,400,&rh,1)){V tc=tex(pl+rh.id,&rh);rc=lit(&rh,tc,sd);}else rc=skyc(r,1);col=L_(col,rc,f*.9f);}
      else if(h.f!=3)col=A(col,S(VV(.06f,.07f,.07f),night?.08f:1.f));}
    else if(q->kind==5||q->kind==7){V c=tex(q,&h);faceuv(&h);float u=h.u-floorf(h.u),v=h.v-floorf(h.v);al=(u<.08f||u>.92f||v<.08f||v>.92f)?.6f:.20f;float b;lamp(h.p,&b);col=M(c,A(A(S(sunc,.35f),S(sky1,skyk*.6f)),S(VV(1.f,.62f,.28f),lampk*powf(b/15,1.5f)*1.1f)));}
    else{V c=tex(q,&h);col=lit(&h,c,sd);}
    if(mode!=2&&mode!=4&&!cut){float f=1-expf(-(T+h.t)/fogd);col=L_(col,skyc(VV(d.x,.05f,d.z),0),f);}
    acc=A(acc,S(M(tr,col),al));if(al>=1)return acc;tr=S(M(tr,VV(.85f+.15f*q->c[0],.85f+.15f*q->c[1],.85f+.15f*q->c[2])),1-al);T+=h.t;o=A(h.p,S(d,.02f));
    // step past the pane
    }
  return acc;}
static float tm(float x){x*=exposure;x=x<0?0:x;x=(x*(2.51f*x+.03f))/(x*(2.43f*x+.59f)+.14f);x=x>1?1:x;return powf(x,1/2.2f);}
int main(int c,char**v){if(getenv("GP"))gp=atof(getenv("GP"));if(getenv("AMB"))ambx=atof(getenv("AMB"));cut=getenv("CUT")!=0;FILE*f=fopen(v[1],"rb");int hd[4];if(fread(hd,4,4,f)!=4)return 1;nx=hd[0];ny=hd[1];nz=hd[2];np=hd[3];pl=calloc(np,sizeof(P));if(fread(pl,sizeof(P),np,f)!=np)return 1;size_t n=(size_t)nx*ny*nz;g=malloc(n*2);if(fread(g,2,n,f)!=n)return 2;fclose(f);
  df=malloc(n);for(size_t i=0;i<n;i++)df[i]=g[i]?0:40;
  for(int p=0;p<2;p++)for(int a=0;a<nx;a++)for(int b=0;b<ny;b++)for(int e=0;e<nz;e++){int x=p?nx-1-a:a,y=p?ny-1-b:b,z=p?nz-1-e:e,s=p?1:-1;size_t i=I(x,y,z);int m=df[i];if(!m)continue;
    for(int k=0;k<13;k++){static const int O[13][3]={{1,0,0},{1,1,0},{1,-1,0},{1,0,1},{1,0,-1},{1,1,1},{1,1,-1},{1,-1,1},{1,-1,-1},{0,1,0},{0,1,1},{0,1,-1},{0,0,1}};int X=x+s*O[k][0],Y=y+s*O[k][1],Z=z+s*O[k][2];if(X<0||Y<0||Z<0||X>=nx||Y>=ny||Z>=nz)continue;int q=df[I(X,Y,Z)]+1;if(q<m)m=q;}df[i]=m;}
  bl=calloc(n,1);uint32_t*qu=malloc(n*8);size_t qa=0,qe=0,cap=n*2;for(size_t i=0;i<n;i++)if(pl[g[i]].emit){bl[i]=pl[g[i]].emit;qu[qe++]=i;}
  while(qa<qe){size_t i=qu[qa++];int l=bl[i];if(l<2)continue;int z=i%nz,y=(i/nz)%ny,x=i/nz/ny;for(int k=0;k<6;k++){int X=x+(k==0)-(k==1),Y=y+(k==2)-(k==3),Z=z+(k==4)-(k==5);if(X<0||Y<0||Z<0||X>=nx||Y>=ny||Z>=nz)continue;size_t j=I(X,Y,Z);if(pl[g[j]].kind==1)continue;if(bl[j]+1<l&&qe<cap){bl[j]=l-1;qu[qe++]=j;}}}free(qu);
  if(c>3&&v[3][0]!='-'){f=fopen(v[3],"wb");fwrite(bl,1,n,f);fclose(f);}
  FILE*cf=fopen(v[2],"r");char out[300];int W,Hh,aa,ort;float ex,ey,ez,tx,ty,tz,fov;
  // out W H aa samples mode(0 day,1 night,2 plan,3 evening,4 elevation) ortho eye target fov|width clip fog
  while(fscanf(cf,"%299s %d %d %d %d %d %d %f %f %f %f %f %f %f %d %d %d %d %d %d %f",out,&W,&Hh,&aa,&ns,&mode,&ort,&ex,&ey,&ez,&tx,&ty,&tz,&fov,c0,c0+1,c0+2,c1,c1+1,c1+2,&fogd)==21){
    clipd=(c0[0]>0||c0[2]>0||c1[0]<nx||c1[2]<nz||mode==4);int lim[3]={nx,ny,nz};for(int k=0;k<3;k++){if(c0[k]<0)c0[k]=0;if(c1[k]>lim[k])c1[k]=lim[k];}
    night=mode==1;exposure=.86f;skyk=1;lampk=1.5f;sun=N(VV(.52f,.60f,.60f));sunc=VV(1.75f,1.52f,1.18f);sky0=VV(.17f,.34f,.66f);sky1=VV(.56f,.66f,.78f);skyk=.72f;
    if(mode==4){sunc=S(sunc,.75f);sun=N(VV(.42f,.75f,.5f));}
    if(night){sun=N(VV(-.45f,.62f,.55f));sunc=VV(.075f,.095f,.17f);sky0=VV(.006f,.010f,.032f);sky1=VV(.030f,.042f,.085f);lampk=2.3f;exposure=1.25f;}
    if(mode==3){sun=N(VV(.80f,.26f,.46f));sunc=VV(1.9f,1.16f,.58f);sky0=VV(.15f,.24f,.50f);sky1=VV(.80f,.56f,.42f);lampk=1.9f;}
    if(ns<1)ns=1;
    V e=VV(ex,ey,ez),fw=N(VV(tx-ex,ty-ey,tz-ez));V up=fabsf(fw.y)>.99f?VV(0,0,-1):VV(0,1,0);V rt=N(X_(fw,up)),uu=X_(rt,fw);int ch=cut?4:3;uint8_t*im=malloc((size_t)W*Hh*ch);
    #pragma omp parallel for schedule(dynamic,4)
    for(int y=0;y<Hh;y++)for(int x=0;x<W;x++){uint32_t sd=((uint32_t)(y*W+x))*2654435761u|1;rs(&sd);rs(&sd);V s=VV(0,0,0);float al=0;for(int k=0;k<aa*aa;k++){float px=(x+(k%aa+rf(&sd))/aa)/W*2-1,py=1-(y+(k/aa+rf(&sd))/aa)/Hh*2;V o,d;if(ort){float hw=fov/2,hh=hw*Hh/W;o=A(e,A(S(rt,px*hw),S(uu,py*hh)));d=fw;}else{float t=tanf(fov*.0087266f);d=N(A(fw,A(S(rt,px*t),S(uu,py*t*Hh/W))));o=e;}
        V q=shade(o,d,&sd);if(opq<=0)continue;al+=opq;q=S(q,1/opq);s=A(s,S(VV(tm(q.x),tm(q.y),tm(q.z)),opq));}
      s=S(s,cut?(al>0?1/al:0):1.f/(aa*aa));float lum=.3f*s.x+.59f*s.y+.11f*s.z,k=.98f;uint8_t*p=im+ch*((size_t)y*W+x);if(cut)p[3]=255*al/(aa*aa)+.5f;float R[3]={lum+(s.x-lum)*k,lum+(s.y-lum)*k,lum+(s.z-lum)*k};for(int j=0;j<3;j++)p[j]=R[j]<0?0:R[j]>1?255:R[j]*255;}
    f=fopen(out,"wb");if(!cut)fprintf(f,"P6\n%d %d\n255\n",W,Hh);fwrite(im,1,(size_t)W*Hh*ch,f);fclose(f);free(im);}
  return 0;}
