// Two examples of each feature. Keep the multi-site view readable offline
// and in browsers without scripting.
const options = document.querySelector('.examples');
const descriptions = document.querySelectorAll('.capabilities article');
const context = document.querySelector('.context');
const work = context.textContent;
const home = 'Start with the Wi-Fi you use every day. Add another AP when you need one.';
const upkeepHeading = document.querySelector('.capabilities article:last-child h3');
const upkeep = upkeepHeading.textContent;
for (const button of options.querySelectorAll('button')) {
  button.addEventListener('click', () => {
    const personal = button.dataset.mode === 'home';
    for (const choice of options.querySelectorAll('button')) {
      choice.setAttribute('aria-pressed', String(choice === button));
    }
    for (const article of descriptions) {
      const [business, lab] = article.querySelectorAll('p');
      business.hidden = personal;
      lab.hidden = !personal;
    }
    upkeepHeading.textContent = personal ? 'Back up before you tinker' : upkeep;
    context.textContent = personal ? home : work;
  });
}
options.hidden = false;


// Let visitors compare models without losing their selected map pin.
const campus=document.querySelector('.campus');
const toggle=document.querySelector('#view-ap');
const table=document.querySelector('#ap-preview');
const detail=document.querySelector('#readout');
const tour=document.querySelector('#open-list');
toggle.hidden=false;
toggle.onclick=()=>{
  const comparing=table.hidden;
  campus.classList.toggle('table-mode',comparing);
  table.hidden=tour.hidden=!comparing;
  detail.hidden=comparing;
  toggle.textContent=comparing?'Show hotel map':'Compare 5 APs';
  toggle.setAttribute('aria-expanded',String(comparing));
};
