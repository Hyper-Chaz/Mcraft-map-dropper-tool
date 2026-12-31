#!/usr/bin/env python3
"""Pictures of a drawn line on natural land, without the app.

  gcc -O3 -fopenmp -o /tmp/ray tools/ray.c -lm
  cd engine && go test -c -o /tmp/draw.test .
  python3 tools/drawn.py out.jpg SHAPE LAND ASK VIEW...

SHAPE is one from drawShapes in draw_test.go, LAND a biome and how hilly, such as mountains:1.6, and ASK a drawAsk as JSON,
such as {"kind":"road","style":"Country lane","wide":5}. A VIEW is ex,ey,ez>ax,ay,az>fov: where from, where to and how
wide, in blocks, with 0, 0 in the middle and heights from the bottom of the picture. Straight down needs a tiny offset."""
import subprocess,sys,os,math,json
import numpy as np
from PIL import Image
out,shape,land,ask=sys.argv[1:5]; W=int(os.environ.get('W','900'));H=int(os.environ.get('H','560'))
if os.environ.get('KEEP')!='1':
    r=subprocess.run([os.environ.get('BIN','/tmp/draw.test'),'-test.v','-test.run','TestDrawPictures'],cwd=os.path.join(os.path.dirname(os.path.abspath(__file__)),'..','engine'),env={**os.environ,'RAY':'/tmp/dp.bin','ASK':ask,'SHAPE':shape,'LAND':land},capture_output=True,text=True)
    if r.returncode: print(r.stdout[-3000:],r.stderr[-3000:]); sys.exit(1)
    s=r.stdout; open('/tmp/dp.txt','w').write(s)
s=open('/tmp/dp.txt').read(); l=[x for x in s.split('\n') if 'SIZE' in x][0]; print(l[-200:])
w,h,d=map(int,l.split('SIZE ')[1].split()[:3])
views=sys.argv[5:] or ['0,130,190>0,30,0>50']; ims=[]
with open('/tmp/dp.cam','w') as f:
    for i,v in enumerate(views):
        mode=0
        if v[0]=='n': mode=1; v=v[1:]
        e,a,fov=v.split('>'); e=list(map(float,e.split(','))); a=list(map(float,a.split(',')))
        for q in(e,a): q[0]+=132; q[2]+=132
        f.write(f"/tmp/dp{i}.ppm {W} {H} 1 2 {mode} 0 {' '.join(map(str,e+a))} {fov} 0 0 0 9999 9999 9999 3000\n")
subprocess.run(['/tmp/ray','/tmp/dp.bin','/tmp/dp.cam'],check=True)
ims=[Image.open(f'/tmp/dp{i}.ppm') for i in range(len(views))]; c=2 if len(ims)>1 else 1; R=-(-len(ims)//c); S=Image.new('RGB',(W*c,H*R))
for i,m in enumerate(ims): S.paste(m,(W*(i%c),H*(i//c)))
S.save(out,quality=88)
