# Draws the pictures on the first-launch screens, with see-through sky. Needs ray.c built as "ray":
#   gcc -O3 -ffast-math -fopenmp -o ray ray.c -lm && python3 intro.py ./ray OUT_FOLDER [scene]
import subprocess,sys,os,math
import numpy as np
from PIL import Image,ImageFilter
E=os.path.join(os.path.dirname(os.path.abspath(__file__)),'../engine');RAY,OUT=os.path.abspath(sys.argv[1]),sys.argv[2]
V={ # scene: angle round it, angle above it, distance, height looked at, sideways shift, light (0 day, 3 evening), picture height
 'brickie':(78,11,106,29,0,3,1130),'wifi':(78,9,106,33,0,3,1180),'world':(82,24,92,30,0,3,1000),'done':(78,11,108,33,0,3,1000)}
S=float(os.environ.get('SCALE','1'));W=int(1080*S)
subprocess.run(['go','test','-c','-o','/tmp/intro.test','.'],cwd=E,check=True)
for n in [n for n in sys.argv[3:] or V if n in V]:
    r=subprocess.run(['/tmp/intro.test','-test.v','-test.run','TestIntroScenes'],cwd=E,env={**os.environ,'RAY':'/tmp/intro.bin','SCENE':n},capture_output=True,text=True)
    if r.returncode:raise SystemExit(r.stdout[-2000:]+r.stderr[-2000:])
    w,h,d,g=map(int,r.stdout.split('SIZE '+n)[1].split()[:4]);a,el,far,look,side,mode,H=V[n];H=int(H*S);mode=int(os.environ.get('MODE',mode));a,el=math.radians(a),math.radians(el)
    t=(10+w/2+side,look,10+d/2);e=(t[0]+far*math.cos(a)*math.cos(el),t[1]+far*math.sin(el),t[2]+far*math.sin(a)*math.cos(el))
    open('/tmp/intro.cam','w').write(f"/tmp/intro.raw {W} {H} {2 if S>=1 else 1} 3 {mode} 0 {' '.join(map(str,e+t))} 30 0 {g+2} 0 9999 9999 9999 26000\n")
    subprocess.run([RAY,'/tmp/intro.bin','/tmp/intro.cam'],check=True,env={**os.environ,'CUT':'1','GP':'0','AMB':'.12'})
    im=Image.fromarray(np.fromfile('/tmp/intro.raw',np.uint8).reshape(H,W,4),'RGBA')
    if n in('wifi','world'): # the signal and the arrow glow the blue of MapDrop's icon
        a=np.asarray(im).astype(float);r,gr,bl=a[...,0],a[...,1],a[...,2]
        if n=='wifi':m=(a[...,:3].min(2)>170)&(np.arange(H)[:,None]<H*.36);a[m,:3]=a[m,:3]*(.42,.90,1)
        else:m=(bl>gr*1.02)&(bl>r*1.9)&(gr>90);a[m,:3]=np.clip(a[m,:3]*(1,1.12,1.12)+(20,46,50),0,255)
        g=Image.fromarray((m*255).astype(np.uint8));bg=Image.new('RGBA',im.size,(70,205,255,0))
        for q in(40,16):l=Image.new('RGBA',im.size,(70,205,255));l.putalpha(g.filter(ImageFilter.GaussianBlur(q*S)));bg=Image.alpha_composite(bg,l)
        im=Image.alpha_composite(bg,Image.fromarray(a.astype(np.uint8),'RGBA'))
    im.save(f'{OUT}/{n}.webp',quality=84,method=6);print(n,w,h,d,os.path.getsize(f'{OUT}/{n}.webp')//1024,'KB')
if not sys.argv[3:] or 'drop' in sys.argv[3:]: # the first screen is MapDrop's own artwork, kept inside its rounded corners
    a=Image.open(E+'/../art/mapdrop.png').convert('RGB');W=a.width;y,x=np.mgrid[0:W,0:W].astype(float)/W;r=.235;k=.5-.012-r
    m=np.clip((r-np.hypot(np.maximum(abs(x-.5)-k,0),np.maximum(abs(y-.5)-k,0)))/.05,0,1);m=m*m*(3-2*m);im=a.convert('RGBA');im.putalpha(Image.fromarray((m*255).astype(np.uint8)))
    c=int(W*.068);im.crop((c,0,W-c,int(W*.94))).resize((1080,int(1080*.94/.864)),Image.LANCZOS).save(f'{OUT}/drop.webp',quality=86,method=6)
