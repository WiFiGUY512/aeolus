// Each stop opens the corresponding screen of Aeolus. Only read-only
// controls are highlighted or opened, never a configuration action.
const overview = '/sites/demo/overview';
const steps = [
  ['overview','Check the network',overview,
    'The banquet team reports a tablet offline. All five APs are in sync. Find the single failed join among the last day’s events.',
    'button.kcard:has(.kfig.warn)'],
  ['incident','Inspect the failure',overview,
    'The Ballroom AP accepted association, then the key exchange failed. Check the saved passphrase on the tablet before investigating DHCP.',
    'dialog.failures .attemptrow.failed'],
  ['client','Verify recovery','/clients/02:00:00:00:01:04/activity',
    'Compare the two attempts on Banquet-iPad. The newer one reached the internet in 423 ms. Expand its row to inspect the address, gateway and DNS steps.',
    '.attemptrow:not(.failed)'],
  ['profile','Check the scope','/profiles/standard/offered',
    'Hotel standard serves both buildings. A shared password change could affect five APs. The recovered tablet gives you a reason to leave that profile alone.',
    '.panel:has(.row)'],
  ['local','Compare networks','/sites/pavilion/networks',
    'Pavilion uses Hotel standard plus Conference rooms. Find Stage Crew on VLAN 40. This gives the event team its own network without adding it in the main building.',
    '.netcard'],
  ['changes','Hand off the case','/changes',
    'Change #33 set the main building’s 5 GHz width to 80 MHz. The tablet later joined with no network change. Log the failed key exchange and successful retry in the ticket.',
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
  pick('#count').textContent='Step 0'+(step+1)+' / 0'+steps.length;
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
      : doc.querySelector(target);
    if (!item) return;
    observer.disconnect();
    if (id==='incident' && !item.classList.contains('opened')) item.click();

    if (id==='local') item.style.scrollMarginTop='75px';
    item.style.outline='2px solid #079cae';
    item.style.outlineOffset='-2px';
    if (id!=='incident' && item.getBoundingClientRect().bottom>frame.clientHeight) {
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
