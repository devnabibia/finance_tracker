<script>
  import { onMount } from 'svelte';
  import { BellRing, Plus, Check, Trash2, CalendarClock, CircleAlert, ReceiptText, X } from 'lucide-svelte';

  const API = import.meta.env.PROD ? '' : (import.meta.env.VITE_API_URL || '');
  let bills = [];
  let loading = true;
  let saving = false;
  let error = '';
  let notice = '';
  let showForm = false;
  let form = { title: '', category: 'Bills', amount: '', currency: 'KES', dueDate: today(), notes: '' };

  $: unpaid = bills.filter(b => b.status === 'unpaid');
  $: overdue = unpaid.filter(b => daysUntil(b.dueDate) < 0);
  $: dueSoon = unpaid.filter(b => daysUntil(b.dueDate) >= 0 && daysUntil(b.dueDate) <= 7);
  $: upcomingTotal = unpaid.reduce((sum,b) => sum + Number(b.amount || 0), 0);

  onMount(loadBills);

  function today() {
    const d = new Date();
    return [d.getFullYear(),String(d.getMonth()+1).padStart(2,'0'),String(d.getDate()).padStart(2,'0')].join('-');
  }
  function daysUntil(value) {
    const now = new Date();
    const start = new Date(now.getFullYear(),now.getMonth(),now.getDate());
    const due = new Date(value + 'T00:00:00');
    return Math.round((due-start)/86400000);
  }
  function dueLabel(value) {
    const days = daysUntil(value);
    if (days < 0) return `Overdue by ${Math.abs(days)} day${Math.abs(days)===1?'':'s'}`;
    if (days === 0) return 'Due today';
    if (days === 1) return 'Due tomorrow';
    return `Due in ${days} days`;
  }
  function money(value,currency='KES') {
    try { return new Intl.NumberFormat('en-KE',{style:'currency',currency,maximumFractionDigits:currency==='KES'?0:2}).format(value || 0); }
    catch (_) { return `${currency} ${Number(value || 0).toFixed(2)}`; }
  }
  async function loadBills() {
    loading = true; error = '';
    try {
      const response = await fetch(API + '/api/bills',{credentials:'include'});
      if (!response.ok) throw new Error('Could not load your bill reminders.');
      bills = await response.json();
    } catch (e) { error = e.message || 'Could not connect to the finance API.'; }
    finally { loading = false; }
  }
  async function addBill() {
    if (!form.title.trim() || Number(form.amount)<=0 || !form.dueDate) return;
    saving = true; error = ''; notice = '';
    try {
      const response = await fetch(API + '/api/bills',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({...form,amount:Number(form.amount)})});
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'Could not save this reminder.');
      bills = [body,...bills]; showForm = false;
      form = {title:'',category:'Bills',amount:'',currency:'KES',dueDate:today(),notes:''};
      notice = 'Bill reminder added.';
    } catch (e) { error = e.message || 'Could not save this reminder.'; }
    finally { saving = false; }
  }
  async function markPaid(bill) {
    error = ''; notice = '';
    try {
      const response = await fetch(API + '/api/bills/' + bill.id,{method:'PATCH',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({status:bill.status==='paid'?'unpaid':'paid'})});
      if (!response.ok) { const body=await response.json(); throw new Error(body.error || 'Could not update reminder.'); }
      bills = bills.map(item => item.id===bill.id ? {...item,status:bill.status==='paid'?'unpaid':'paid'} : item);
      notice = bill.status==='paid' ? 'Bill marked as unpaid.' : 'Bill marked as paid.';
    } catch (e) { error = e.message || 'Could not update reminder.'; }
  }
  async function removeBill(bill) {
    if (!confirm(`Delete the reminder for ${bill.title}?`)) return;
    error = '';
    try {
      const response = await fetch(API + '/api/bills/' + bill.id,{method:'DELETE',credentials:'include'});
      if (!response.ok) throw new Error('Could not delete this reminder.');
      bills = bills.filter(item => item.id!==bill.id);
    } catch (e) { error = e.message || 'Could not delete this reminder.'; }
  }
</script>

<section class="bills-page">
  <div class="bills-heading">
    <div><span class="bills-eyebrow">STAY AHEAD OF PAYMENTS</span><h1>Bill reminders</h1><p>Keep rent, utilities, subscriptions and repayments on schedule.</p></div>
    <button class="bills-primary" on:click={() => showForm = !showForm}>{#if showForm}<X size={16}/> Close{:else}<Plus size={16}/> Add a bill{/if}</button>
  </div>

  {#if error}<div class="bills-alert error" role="alert">{error}<button on:click={loadBills}>Retry</button></div>{/if}
  {#if notice}<div class="bills-alert success" role="status">{notice}</div>{/if}

  <div class="bills-stats">
    <article><span><ReceiptText size={17}/> Unpaid bills</span><strong>{unpaid.length}</strong><small>Payments still outstanding</small></article>
    <article><span><CircleAlert size={17}/> Overdue</span><strong class:danger-text={overdue.length>0}>{overdue.length}</strong><small>Need your attention</small></article>
    <article><span><CalendarClock size={17}/> Due in 7 days</span><strong>{dueSoon.length}</strong><small>Upcoming this week</small></article>
    <article><span><BellRing size={17}/> Outstanding total</span><strong>{money(upcomingTotal)}</strong><small>Unpaid amounts in listed currencies are not converted</small></article>
  </div>

  {#if showForm}
    <form class="bill-form" on:submit|preventDefault={addBill}>
      <div class="bill-form-title"><div><strong>New bill reminder</strong><small>Only you can see these reminders.</small></div></div>
      <div class="bill-form-grid">
        <label>Bill or payment<input bind:value={form.title} maxlength="140" required placeholder="e.g. House rent"/></label>
        <label>Category<select bind:value={form.category}><option>Bills</option><option>Housing</option><option>Utilities</option><option>Internet</option><option>Loan repayment</option><option>Subscription</option><option>Other</option></select></label>
        <label>Amount<input type="number" min="0.01" step="0.01" bind:value={form.amount} required placeholder="0.00"/></label>
        <label>Currency<select bind:value={form.currency}><option value="KES">KES</option><option value="USD">USD</option><option value="EUR">EUR</option><option value="GBP">GBP</option></select></label>
        <label>Due date<input type="date" bind:value={form.dueDate} required/></label>
        <label class="bill-notes">Notes (optional)<input bind:value={form.notes} maxlength="500" placeholder="Account or payment reference"/></label>
      </div>
      <div class="bill-form-actions"><button type="button" class="bills-secondary" on:click={() => showForm=false}>Cancel</button><button class="bills-primary" type="submit" disabled={saving}>{saving?'Saving…':'Save reminder'}</button></div>
    </form>
  {/if}

  <div class="bills-list-panel">
    <div class="bills-list-heading"><div><h2>Your payments</h2><p>Upcoming and completed bill reminders</p></div><button class="bills-refresh" on:click={loadBills}>Refresh</button></div>
    {#if loading}
      <div class="bills-empty">Loading reminders…</div>
    {:else if bills.length===0}
      <div class="bills-empty"><span><BellRing size={22}/></span><strong>No bill reminders yet</strong><p>Add your first payment to keep track of its due date.</p><button class="bills-primary" on:click={() => showForm=true}><Plus size={15}/> Add a bill</button></div>
    {:else}
      <div class="bill-items">
        {#each bills as bill (bill.id)}
          <article class:bill-paid={bill.status==='paid'} class:bill-overdue={bill.status==='unpaid' && daysUntil(bill.dueDate)<0} class="bill-item">
            <div class="bill-date"><strong>{new Date(bill.dueDate+'T00:00:00').toLocaleDateString('en-KE',{day:'2-digit'})}</strong><small>{new Date(bill.dueDate+'T00:00:00').toLocaleDateString('en-KE',{month:'short'})}</small></div>
            <div class="bill-detail"><strong>{bill.title}</strong><span>{bill.category}{bill.notes?' · '+bill.notes:''}</span><small class:bill-danger={bill.status==='unpaid' && daysUntil(bill.dueDate)<0}>{bill.status==='paid'?'Paid':dueLabel(bill.dueDate)}</small></div>
            <strong class="bill-amount">{money(bill.amount,bill.currency)}</strong>
            <div class="bill-actions"><button class="bill-paid-button" on:click={() => markPaid(bill)} title={bill.status==='paid'?'Mark unpaid':'Mark paid'}>{#if bill.status==='paid'}<Check size={16}/> Paid{:else}<Check size={16}/> Mark paid{/if}</button><button class="bill-delete" aria-label="Delete reminder" on:click={() => removeBill(bill)}><Trash2 size={15}/></button></div>
          </article>
        {/each}
      </div>
    {/if}
  </div>
  <p class="bills-disclaimer">These are in-app reminders. They do not send SMS, email or push notifications, and marking a bill paid does not create a ledger transaction automatically.</p>
</section>

<style>
  .bills-page{display:grid;gap:20px;color:#263247}.bills-heading{display:flex;align-items:flex-end;justify-content:space-between;gap:20px}.bills-eyebrow{font-size:10px;letter-spacing:1.5px;font-weight:750;color:#8d9b94}.bills-heading h1{font:800 27px Manrope,sans-serif;letter-spacing:-1px;margin:9px 0 7px}.bills-heading p,.bills-list-heading p{margin:0;color:#8994a2;font-size:12px}.bills-primary,.bills-secondary{display:inline-flex;align-items:center;justify-content:center;gap:7px;border:1px solid transparent;border-radius:9px;padding:10px 14px;font-size:12px;font-weight:700;cursor:pointer}.bills-primary{background:#2d755c;color:#fff}.bills-primary:disabled{opacity:.6}.bills-secondary{background:#fff;border-color:#e5e9ef;color:#5b6575}.bills-stats{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:13px}.bills-stats article,.bill-form,.bills-list-panel{background:#fff;border:1px solid #e9edf2;border-radius:13px}.bills-stats article{padding:17px;display:grid;gap:8px}.bills-stats article>span{display:flex;align-items:center;gap:7px;color:#7c8795;font-size:11px}.bills-stats article>span svg{color:#6e9b83}.bills-stats strong{font:800 23px Manrope,sans-serif}.bills-stats small{font-size:10px;color:#9aa3af;line-height:1.5}.danger-text{color:#bd705b}.bill-form{padding:20px}.bill-form-title{margin-bottom:16px}.bill-form-title strong,.bill-form-title small{display:block}.bill-form-title strong{font-size:14px}.bill-form-title small{font-size:11px;color:#98a1ad;margin-top:4px}.bill-form-grid{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:13px}.bill-form-grid label{display:grid;gap:7px;color:#596477;font-size:11px;font-weight:650}.bill-form-grid input,.bill-form-grid select{height:39px;border:1px solid #e5e9ef;border-radius:8px;padding:0 10px;background:#fff;color:#39465a;font:inherit;font-weight:400;min-width:0}.bill-form-grid input:focus,.bill-form-grid select:focus{outline:2px solid #83b49b55;border-color:#83b49b}.bill-form-actions{display:flex;justify-content:flex-end;gap:9px;margin-top:17px}.bills-list-panel{padding:20px}.bills-list-heading{display:flex;justify-content:space-between;align-items:center}.bills-list-heading h2{font:750 15px Manrope,sans-serif;margin:0 0 5px}.bills-refresh{border:0;background:none;color:#4e8b70;font-size:11px;font-weight:700}.bill-items{margin-top:12px}.bill-item{display:grid;grid-template-columns:48px minmax(0,1fr) auto auto;align-items:center;gap:14px;padding:14px 0;border-bottom:1px solid #f0f2f5}.bill-item:last-child{border-bottom:0}.bill-date{width:42px;height:46px;border-radius:9px;background:#f1f5f2;display:grid;align-content:center;justify-items:center}.bill-date strong{font-size:15px}.bill-date small{font-size:9px;color:#8b968e;text-transform:uppercase}.bill-detail{display:grid;gap:4px;min-width:0}.bill-detail strong{font-size:12px}.bill-detail span{font-size:10px;color:#929baa;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.bill-detail small{font-size:10px;color:#5a9274}.bill-detail .bill-danger{color:#bd705b}.bill-amount{font-size:12px;white-space:nowrap}.bill-actions{display:flex;align-items:center;gap:6px}.bill-paid-button,.bill-delete{display:inline-flex;align-items:center;justify-content:center;gap:5px;border:1px solid #e7ece8;background:#fff;border-radius:7px;padding:7px 9px;color:#58856d;font-size:10px;font-weight:700;white-space:nowrap}.bill-delete{padding:7px;color:#a0a8b4}.bill-paid{opacity:.72}.bill-paid .bill-date{background:#edf4f0}.bill-overdue .bill-date{background:#fbefeb;color:#b96e59}.bills-empty{display:grid;justify-items:center;gap:8px;padding:42px 16px;text-align:center;color:#929baa;font-size:12px}.bills-empty>span{display:grid;place-items:center;width:43px;height:43px;border-radius:13px;background:#edf4f0;color:#5c9476}.bills-empty strong{color:#39465a;font-size:13px}.bills-empty p{margin:0 0 7px}.bills-alert{padding:11px 13px;border-radius:8px;font-size:12px}.bills-alert.error{background:#fff1ed;color:#a55d48}.bills-alert.success{background:#edf6ef;color:#4d8061}.bills-alert button{float:right;border:0;background:none;color:inherit;font-weight:700}.bills-disclaimer{font-size:10px;line-height:1.6;color:#9aa3af;margin:0}.bill-notes{grid-column:span 2}
  @media(max-width:1000px){.bills-stats{grid-template-columns:repeat(2,minmax(0,1fr))}.bill-form-grid{grid-template-columns:repeat(2,minmax(0,1fr))}}
  @media(max-width:650px){.bills-heading{align-items:flex-start;flex-direction:column}.bills-stats{gap:9px}.bills-stats article{padding:13px}.bill-item{grid-template-columns:42px minmax(0,1fr) auto;gap:9px}.bill-amount{grid-column:2;grid-row:2}.bill-actions{grid-column:3;grid-row:1 / span 2;flex-direction:column;align-items:stretch}.bill-paid-button{font-size:9px;padding:7px}.bill-form-grid{grid-template-columns:1fr}.bill-notes{grid-column:auto}.bills-list-panel{padding:15px}}
</style>
