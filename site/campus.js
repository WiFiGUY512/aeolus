// An architectural illustration of the sample hotel. Points are in site
// coordinates, with z above the plaza. The rings illustrate radio locations.
(() => {
  const drawing = document.getElementById('drawing');
  const project = (x,y,z=0) => [350+x-y, 108+(x+y)*.53-z];
  const point = xyz => project(...xyz).join(',');
  const pieces = [`<defs>
    <radialGradient id="wash"><stop stop-color="#0df0fb" stop-opacity=".45"/><stop offset="1" stop-color="#15dbea" stop-opacity="0"/></radialGradient>
    <radialGradient id="amber"><stop stop-color="#ffbe60" stop-opacity=".52"/><stop offset="1" stop-color="#f89f3e" stop-opacity="0"/></radialGradient>
    <linearGradient id="roof" x2=".8" y2=".7"><stop stop-color="#287187"/><stop offset="1" stop-color="#12455d"/></linearGradient>
    <radialGradient id="fade"><stop offset=".4" stop-color="white"/><stop offset="1" stop-color="black"/></radialGradient>
    <mask id="edge"><ellipse cx="350" cy="285" rx="440" ry="320" fill="url(#fade)"/></mask>
    <pattern id="dots" width="13" height="13" patternUnits="userSpaceOnUse"><circle cx="2" cy="2" r=".8" fill="#7aa8b8" opacity=".5"/></pattern>
  </defs>
  <g mask="url(#edge)"><rect x="-100" y="-40" width="900" height="700" fill="url(#dots)"/>`];
  function path(points, stroke, width=1, fill='none', close=false) {
    pieces.push('<path d="M'+points.map(point).join('L')+(close?'Z':'')+'" fill="'+fill+'" stroke="'+stroke+'" stroke-width="'+width+'" stroke-linejoin="round"/>');
  }
  function slab(x,y,w,d,z,fill,stroke='#3c8291',width=1) {
    path([[x,y,z],[x+w,y,z],[x+w,y+d,z],[x,y+d,z]],stroke,width,fill,true);
  }
  function box(x,y,w,d,base,h,top,left,right,stroke='#52a5b8') {
    const a=x+w,b=y+d,z=base+h;
    path([[x,b,base],[a,b,base],[a,b,z],[x,b,z]],stroke,.85,left,true);
    path([[a,b,base],[a,y,base],[a,y,z],[a,b,z]],stroke,.85,right,true);
    slab(x,y,w,d,z,top,stroke,.95);
  }
  for(let i=-300;i<700;i+=39) {
    path([[-350,i],[710,i]],'#42809c45',.7);
    path([[i,-350],[i,710]],'#42809c45',.7);
  }
  for(let i=-12;i<=12;i++) {
    const line=[];
    for(let j=-4;j<=74;j++) line.push([j*10-200, 37*i+110+34*Math.sin(j/8+i*.13)+19*Math.cos(j/5+i*.12),0]);
    path(line,'#45879964',1.1);
  }
  pieces.push('</g>');
  box(0,0,320,320,-13,13,'#0e3447','#0a2232','#081f30','#417d94');
  slab(5,5,310,310,0,'#113b4c','#67b4be');
  for(let i=15;i<=305;i+=10) {
    path([[i,5],[i,315]],'#57909e44',.65);
    path([[5,i],[315,i]],'#57909e44',.65);
  }
  // Courtyard, arrival lane and pedestrian crossing.
  slab(138,6,59,308,0,'#0a2739');
  for(let y=9;y<306;y+=17) path([[168,y],[168,y+8]],'#6da5b1',1.2);
  for(let y=165;y<189;y+=5) slab(150,y,36,2,0,'#829ca6','none');
  slab(196,6,118,306,0,'#144956');
  slab(207,152,93,77,0,'#154054');
  slab(208,245,74,40,0,'#117789','#51c6d3');
  for(let t=1;t<6;t++) path([[210+12*t,247],[210+12*t,283]],'#5bb4c5',.7);
  function tree(x,y,h) {
    path([[x,y],[x,y,h]],'#5ab9b7',1.6);
    for(const k of [0,5,10]) {
      const b=h*.4+k, w=8-k*.32;
      path([[x-w,y,b],[x,y-w,b],[x,y,b+14]],'#389f9a',.7,'#1b6d72',true);
      path([[x-w,y,b],[x,y+w,b],[x,y,b+14]],'#4cbdaf',.7,'#218883',true);
      path([[x,y+w,b],[x+w,y,b],[x,y-w,b],[x,y,b+14]],'#3aafa9',.7,'#165159',true);
    }
  }
  function hotel(x,y,w,d,floors) {
    const h=floors*19;
    slab(x+7,y+6,w+8,d+8,0,'#061a2b80','none');
    box(x,y,w,d,0,h,'url(#roof)','#0d2d42','#0b2436','#7ed0da');
    for(let f=0;f<floors;f++) {
      const z=f*19;
      path([[x,y+d,z+16],[x+w,y+d,z+16],[x+w,y,z+16]],'#4694a5',1.25);
      for(const front of [true,false]) {
        const position=(k,a)=>front?[x+k,y+d,a]:[x+w,y+k,a];
        for(let k=5;k<(front?w:d)-8;k+=11) {
          const glow=(k+f*17+x)%13;
          const tint=glow<3?'#ffd094':glow<6?'#69ced9':glow<9?'#36738b':'#244e63';
          path([position(k,z+3),position(k+7,z+3),position(k+7,z+12),position(k,z+12)],'none',0,tint,true);
          path([position(k+3.5,z+3),position(k+3.5,z+12)],'#1d4958',.7);
        }
      }
    }
    slab(x+4,y+4,w-8,d-8,h,'none','#8fd0d4');
    for(let k=14;k<d-8;k+=10) path([[x+5,y+k,h],[x+w-5,y+k,h]],'#8bdae633',.8);
    for(let k=0;k<3;k++) box(x+10+k*16,y+11,12,18,h,5,'#38829a','#164055','#0d344b','#6ab3be');
  }
  for(let i=24;i<310;i+=31) tree(15,i,19);
  hotel(29,22,101,102,4);
  hotel(29,124,101,83,4);
  box(114,147,26,44,0,20,'#34778a','#102b39','#183c50');
  hotel(29,212,103,76,2);
  for(let i=29;i<140;i+=25) tree(i,300,16);
  hotel(208,28,91,106,3);
  for(let i=158;i<=294;i+=26) tree(304,i,20);
  for(let i=31;i<319;i+=35) if (i<135||i>202) tree(196,i,15);
  for(let i=219;i<290;i+=22) {
    for(let j=166;j<221;j+=22) box(i,j,11,11,0,6,'#468d9b','#173a4b','#173a4b');
  }
  const radios=[
    ['Reception',73,68,79,36],['Lobby',72,162,79,149],
    ['Ballroom',76,254,41,100],['Stage',252,80,60,116],['Terrace',253,188,12,52]
  ];
  const readout=document.getElementById('readout');
  const group=document.querySelector('.pins');
  radios.forEach(([name,x,y,z,ch],i)=>{
    const [px,py]=project(x,y,z);
    const issue=name==='Ballroom';
    const color=issue?'#ffc16b':'#69faff';
    pieces.push(`<ellipse cx="${px}" cy="${py}" rx="110" ry="58" fill="url(#${issue?'amber':'wash'})"/>`);
    for(const r of [27,48,72,97]) {
      pieces.push(`<ellipse cx="${px}" cy="${py}" rx="${r}" ry="${r*.53}" fill="none" stroke="${color}" stroke-width="1.25" opacity="${1-r/121}"/>`);
    }
    const pin=document.createElement('button');
    pin.className='pin';
    pin.style.cssText=`left:${px/7}%;top:${py/5.36}%;--delay:-${i*.55}s`;
    pin.innerHTML='<span><b>'+name+'</b></span>';
    if(issue) pin.dataset.alert='';
    pin.setAttribute('aria-pressed',String(issue));
    pin.onclick=()=>{
      for(const b of group.children) b.setAttribute('aria-pressed',String(b===pin));
      readout.textContent=issue?'Ballroom · 1 failed join ↗':name+' · 5 GHz · Ch '+ch+' ↗';
      readout.href=issue?'tour.html#incident':'demo/#/aps/ap-00112233440'+(i===0?2:i===1?1:i===3?5:4);
      readout.style.color=color;
    };
    group.append(pin);
  });
  drawing.innerHTML=pieces.join('');
  readout.setAttribute('aria-live','polite');
})();
