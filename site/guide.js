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
  checks.querySelector('output').textContent=n+' of 5 checks complete'+(n===5?' · Ready for handoff':'');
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
