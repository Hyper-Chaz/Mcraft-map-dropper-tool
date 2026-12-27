# Makes the app icon and the pictures for docs/ from art/mapdrop.png.
import os
import numpy as np,cv2
from PIL import Image,ImageDraw
HERE=os.path.dirname(os.path.dirname(os.path.abspath(__file__)));RES=HERE+'/android/res';DOCS=HERE+'/docs'
CX,CY,S=627,520,1040 # the part launchers show: the island, the arrow and the landing pad
P=460;src=Image.open(HERE+'/art/mapdrop.png').convert('RGB');art=np.array(src)
# The picture has round corners. Launchers cut their own shape, and slide a little more into view when an icon moves, so
# the colours at its edges are spread softly outwards to fill the corners and a margin all round.
def spread():
    m=Image.new('L',(1254,1254),0);ImageDraw.Draw(m).rounded_rectangle((9,9,1244,1244),radius=232,fill=255);m=np.clip(cv2.GaussianBlur(np.array(m),(0,0),2.5).astype(np.float32)/127.5-1,0,1)
    H=1254+2*P;c=np.zeros((H,H,3),np.float32);w=np.zeros((H,H),np.float32);c[P:-P,P:-P]=art;w[P:-P,P:-P]=m;levels=[(c*w[...,None],w)]
    while min(levels[-1][1].shape)>4: a,b=levels[-1];s=(b.shape[1]//2,b.shape[0]//2);levels.append((cv2.resize(a,s,interpolation=cv2.INTER_AREA),cv2.resize(b,s,interpolation=cv2.INTER_AREA)))
    a,b=levels[-1];f=a/np.maximum(b,1e-4)[...,None]
    for a,b in reversed(levels[:-1]):
        up=cv2.GaussianBlur(cv2.resize(f,(b.shape[1],b.shape[0]),interpolation=cv2.INTER_CUBIC),(0,0),1.2);k=np.clip(b,0,1)[...,None];f=a/np.maximum(b,1e-4)[...,None]*k+up*(1-k)
    return np.clip(f,0,255).astype(np.uint8)
big=spread();x,y,r,w=CX+P,CY+P,S//2,S*3//4;seen=big[y-r:y+r,x-r:x+r];whole=big[y-w:y+w,x-w:x+w]
def put(f,s): os.makedirs(os.path.dirname(f),exist_ok=True);open(f,'w').write(s)
for d,k in(('xhdpi',2),('xxhdpi',3),('xxxhdpi',4)):
    os.makedirs(f'{RES}/mipmap-{d}',exist_ok=True);Image.fromarray(whole).resize((108*k,108*k),Image.LANCZOS).save(f'{RES}/mipmap-{d}/icon_art.webp',quality=92,method=6)
# The one-colour version, for phones that tint their icons.
def path(Q): return 'M'+'L'.join(f'{54+(px-CX)*72/S:.2f},{54+(py-CY)*72/S:.2f}' for px,py in Q)+'z'
land=[(190,385),(270,345),(270,285),(320,285),(320,165),(380,165),(380,88),(512,88),(512,165),(530,165),(530,108),(560,108),(560,162),(640,138),(680,150),(680,92),(706,92),(706,46),(766,46),(766,86),(818,86),(818,128),(872,128),(872,190),(915,190),(915,240),(945,240),(945,222),(998,222),(998,350),(1050,395),(1040,462),(905,556),(738,556),(738,452),(518,452),(518,556),(350,556),(212,462)]
arrow=[(572,506),(684,506),(684,616),(770,616),(628,796),(486,616),(572,616)];pad=[(300,870),(628,800+36),(980,870),(960,960),(628,1000),(320,960)]
put(RES+'/drawable/icon_mono.xml','<?xml version="1.0" encoding="utf-8"?>\n<vector xmlns:android="http://schemas.android.com/apk/res/android" android:width="108dp" android:height="108dp" android:viewportWidth="108" android:viewportHeight="108">\n'+''.join(f'    <path android:fillColor="#ffffff" android:pathData="{path(Q)}" />\n' for Q in(land,arrow,pad))+'</vector>\n')
put(RES+'/mipmap-anydpi-v26/icon.xml','<?xml version="1.0" encoding="utf-8"?>\n<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">\n    <background android:drawable="@mipmap/icon_art" />\n    <foreground android:drawable="@android:color/transparent" />\n    <monochrome android:drawable="@drawable/icon_mono" />\n</adaptive-icon>\n')
os.makedirs(DOCS,exist_ok=True);Image.fromarray(seen).resize((512,512),Image.LANCZOS).save(DOCS+'/icon-512.png')
full=src.convert('RGBA');mask=Image.new('L',(2508,2508),0);ImageDraw.Draw(mask).rounded_rectangle((10,10,2497,2497),radius=462,fill=255);full.putalpha(mask.resize(full.size,Image.LANCZOS));full.resize((640,640),Image.LANCZOS).save(DOCS+'/mapdrop.png')
