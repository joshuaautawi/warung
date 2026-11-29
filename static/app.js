function updateTotal() {
 let total=0,count=0;
 document.querySelectorAll('[data-price]').forEach(input=>{const qty=Math.min(999,Math.max(0,Number(input.value)||0));total+=qty*Number(input.dataset.price);count+=qty;});
 const el=document.getElementById('sale-total');if(el)el.textContent=new Intl.NumberFormat('id-ID',{style:'currency',currency:'IDR',maximumFractionDigits:0}).format(total);
 const c=document.getElementById('item-count');if(c)c.textContent=count;
}
function filterMenus(){const category=document.querySelector('[data-filter].selected')?.dataset.filter||'Semua';const q=(document.getElementById('menu-search')?.value||'').toLocaleLowerCase('id');let visible=0;document.querySelectorAll('.menu-card').forEach(card=>{card.hidden=!(category==='Semua'||card.dataset.category===category)||!card.dataset.name.toLocaleLowerCase('id').includes(q);if(!card.hidden)visible++;});const empty=document.querySelector('.no-results');if(empty)empty.hidden=visible>0;}
document.addEventListener('click',event=>{
 const close=event.target.closest('[data-close]');if(close){document.getElementById('entry-dialog')?.close();return;}
 const step=event.target.closest('[data-step]');if(step){const input=step.parentElement.querySelector('input');input.value=Math.min(999,Math.max(0,(parseInt(input.value)||0)+Number(step.dataset.step)));updateTotal();}
 const filter=event.target.closest('[data-filter]');if(filter){document.querySelectorAll('[data-filter]').forEach(b=>b.classList.toggle('selected',b===filter));filterMenus();}
 const dialog=document.getElementById('entry-dialog');if(event.target===dialog){const rect=dialog.getBoundingClientRect();if(event.clientX<rect.left||event.clientX>rect.right||event.clientY<rect.top||event.clientY>rect.bottom)dialog.close();}
});
document.addEventListener('input',event=>{if(event.target.matches('[data-price]'))updateTotal();if(event.target.id==='menu-search')filterMenus();});
document.addEventListener('htmx:afterSwap',event=>{if(event.detail.target.id==='dialog-content'){const dialog=document.getElementById('entry-dialog');if(!dialog.open)dialog.showModal();updateTotal();}});
document.addEventListener('htmx:responseError',()=>{const error=document.getElementById('form-error');if(error)error.textContent='Penyimpanan belum berhasil. Silakan coba lagi.';else window.alert('Data belum dapat dimuat. Silakan coba lagi.');});
document.addEventListener('htmx:sendError',()=>{const error=document.getElementById('form-error');if(error)error.textContent='Koneksi ke server terputus. Periksa koneksi lalu coba lagi.';else window.alert('Koneksi ke server terputus.');});
function savedToast(){const url=new URL(location.href);if(url.searchParams.get('saved')==='1'||url.searchParams.get('password_updated')==='1'){const toast=document.getElementById('toast');if(toast){if(url.searchParams.get('password_updated')==='1')toast.textContent='Password berhasil diubah.';toast.hidden=false;setTimeout(()=>toast.hidden=true,3500);}url.searchParams.delete('saved');url.searchParams.delete('password_updated');history.replaceState(null,'',url.pathname+url.search);}}
document.addEventListener('DOMContentLoaded',savedToast);
document.addEventListener('htmx:afterSettle',savedToast);
// Revalidate pages restored from the browser's back/forward cache after logout.
window.addEventListener('pageshow',event=>{if(event.persisted)window.location.reload();});
