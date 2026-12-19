// Each stop opens the corresponding screen of Aeolus. Only read-only
// controls are highlighted or opened, never a configuration action.
const overview = '/sites/demo/overview';
const steps = [
  ['fleet','Meet the five APs','/sites/demo/aps',
    'Five models, two buildings, one Wi-Fi network. Compare the 5 GHz channels and power levels. Stage also has a dedicated scan radio.',
    '.orgaps'],
  ['profile','Share a profile','/profiles/standard/offered',
    'Hotel standard gives all five APs the same staff and guest networks. Used at shows exactly which rooms a shared change would reach.',
    '.panel:has(.row)'],
  ['local','Add a local network','/sites/pavilion/networks',
    'The pavilion uses two profiles. Hotel standard supplies the shared networks. Conference rooms adds Stage Crew on VLAN 40 here only.',
    '.netcard'],
  ['wired','Use a spare port','/sites/demo/wired/ethernet',
    'Lobby uses an OpenWrt One. Its eth0 port is the uplink. A room TV could use eth1. Expand the R7800 to compare four LAN ports. Extra ports are optional.',
    '.kindhead'],
  ['radios','Compare radios','/sites/demo/radios/neighbours',
    'The map shows how strongly the APs hear one another. Compare Lobby on channel 36 with Reception on 149. They share the same SSIDs on different channels.',
    '.panel:has(h2)'],
  ['overview','Check the hotel',overview,
    'The evil twin warning flags an unfamiliar AP using the staff network name. Investigate it separately. For the banquet team’s tablet, start with Failed joins.',
    'button.kcard:has(.kfig.warn)'],
  ['incident','Inspect the failure',overview,
    'The Ballroom AP heard the tablet and accepted association. The key exchange failed before DHCP. Check the passphrase saved on the tablet.',
    'dialog.failures .attemptrow.failed'],
  ['client','Verify recovery','/clients/02:00:00:00:01:04/activity',
    'Compare the two attempts on Banquet-iPad. The retry reached the internet in 423 ms. Expand the successful row to see the time spent on each step.',
    '.attemptrow:not(.failed)'],
  ['changes','Check the last change','/changes',
    'Change #33 set the main building’s 5 GHz width to 80 MHz. The tablet recovered without changing the shared password. Try a spare AP now with the quick start.',
    '.change']
];
const pick = s => document.querySelector(s);
const frame = pick('#manager');
const menu = pick('#steps');
steps.forEach(([id,label])=>menu.add(new Option(label,id)));
const go = id => { location.hash=id; };
menu.onchange = () => go(menu.value);
let step = 0;
let observer;
function render() {
  observer?.disconnect();
  step = Math.max(0, steps.findIndex(([id]) => '#'+id === location.hash));
  const [id,label,route,copy] = steps[step];
  menu.value=id;
  document.title='Aeolus • '+label;
  pick('#prompt').textContent=copy;
  pick('#count').textContent='Step '+String(step+1).padStart(2,'0')+' / '+String(steps.length).padStart(2,'0');
  pick('.progress div').style.width=100*(step+1)/steps.length+'%';
  pick('#back').disabled=!step;
  const last=step===steps.length-1;
  pick('#next').href=last?'guide.html':'#'+steps[step+1][0];
  pick('#next').textContent=last?'Quick start →':'Next →';
  pick('#free').href='demo/#'+route;
  // Start each stop afresh, including the two that use the Overview.
  frame.contentWindow.location.replace('demo/?step='+id+'#'+route);
}
frame.onload=()=>{
  const doc=frame.contentDocument;
  const [id,,,,target]=steps[step];
  if (!doc || doc.location.search!=='?step='+id) return;
  doc.body.dataset.tour=id;
  let opened=false;
  function show() {
    if (id==='incident' && !opened) {
      const trigger=doc.querySelector('button.kcard:has(.kfig.warn)');
      if (!trigger || !trigger.textContent.includes('Failed joins')) return;
      opened=true;
      trigger.click();
    }
    const item=id==='local'
      ? [...doc.querySelectorAll(target)].find(el=>el.querySelector('h2')?.textContent.includes('Stage Crew'))
      : id==='wired' ? [...doc.querySelectorAll(target)].find(el=>el.querySelector('strong')?.textContent==='OpenWrt One')
       : id==='radios' ? [...doc.querySelectorAll(target)].find(el=>/Neighbour map/i.test(el.querySelector('h2').textContent))
       : doc.querySelector(target);
    if (!item) return;
    observer.disconnect();
    if (id==='incident' && !item.classList.contains('opened')) item.click();

    if (id==='wired' && item.getAttribute('aria-expanded')==='false') item.click();
     item.style.scrollMarginTop='72px';
    item.style.outline='2px solid #079cae';
    item.style.outlineOffset='-2px';
    if (id==='fleet' || id==='overview') {
       const anchor=id==='fleet'?item:doc.querySelector('.r4cards')||item;
       if (frame.clientWidth<960 || anchor.getBoundingClientRect().top>frame.clientHeight*.55) {
         anchor.style.scrollMarginTop='12px';
         anchor.scrollIntoView({block:'start',inline:'nearest'});
       } else doc.defaultView.scrollTo(0,0);
     } else if (id==='wired') {
       item.scrollIntoView({block:'center',inline:'nearest'});
     } else if (id!=='incident' && item.getBoundingClientRect().bottom>frame.clientHeight) {
      item.scrollIntoView({block:item.offsetHeight>frame.clientHeight*.72?'start':'center',inline:'nearest'});
    }
  }
  observer=new MutationObserver(show);
  observer.observe(doc.body,{childList:true,subtree:true});
  show();
};
pick('#back').onclick=()=>{if(step) go(steps[step-1][0]);};
window.addEventListener('hashchange',render);
render();
