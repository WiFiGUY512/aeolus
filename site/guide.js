const printButton=document.querySelector('#print');
printButton.hidden=false;
printButton.onclick=()=>window.print();
const copy=document.querySelector('#copy');
if(navigator.clipboard) {
  copy.hidden=false;
  copy.onclick=async()=>{
    try {
      await navigator.clipboard.writeText(document.querySelector('#commands').textContent);
      copy.textContent='Copied';
    } catch {
      copy.textContent='Select text to copy';
    }
    setTimeout(()=>{copy.textContent='Copy commands';},2500);
  };
}
const checks=document.querySelector('.checks');
function update() {
  const n=checks.querySelectorAll(':checked').length;
  checks.querySelector('output').textContent=n+' of 5 checks complete'+(n===5?' · Ready to expand':'');
}
checks.addEventListener('change',update);
window.addEventListener('pageshow',update);
const links=[...document.querySelectorAll('aside nav a')];
function current() {
  const active=links.filter(a=>document.querySelector(a.hash).getBoundingClientRect().top<130).pop()||links[0];
  for(const link of links) {
    if(link===active) link.setAttribute('aria-current','location');
    else link.removeAttribute('aria-current');
  }
}
window.addEventListener('scroll',current,{passive:true});
current();

const choices=document.querySelector('.choice');
const setup=[...choices.querySelectorAll('button')];
function choosePath(path) {
  for(const button of setup) button.setAttribute('aria-pressed',String(button.dataset.path===path));
  for(const item of document.querySelectorAll('[data-for]')) item.hidden=item.dataset.for!==path;
  checks.querySelectorAll('input').forEach(el=>el.checked=false);
  update();
}
setup.forEach(button=>button.onclick=()=>{
  if(button.getAttribute('aria-pressed')!=='true') choosePath(button.dataset.path);
});
choosePath(location.hash==='#tagged'?'site':'home');
choices.hidden=false;
function revealPackages(){
  for(const id of ['#packages','#aeolus-find']) if(location.hash===id) document.querySelector(id).open=true;
}
revealPackages();
window.addEventListener('hashchange',revealPackages);
const systems=document.querySelector('#host');
const commands=document.querySelector('#commands');
const linux=commands.textContent;
systems.onchange=()=>{
  const pve=systems.value==='pve';
  commands.textContent=pve?linux.replace('sh "$base/deploy/install.sh"','sh "$base/deploy/proxmox.sh" --bridge vmbr0'):linux;
  document.querySelector('#target').textContent=pve?'Proxmox VE · vmbr0':'Debian or Ubuntu';
};
systems.closest('label').hidden=false;
