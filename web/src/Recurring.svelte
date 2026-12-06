<script>
  import { onMount } from 'svelte';
  import { Plus, Repeat2, CalendarClock, Pause, Play, Trash2, CheckCircle2, RefreshCw } from 'lucide-svelte';

  const API = import.meta.env.PROD ? '' : (import.meta.env.VITE_API_URL || '');
  const categories = ['Food & dining','Housing','Transport','Shopping','Health','Salary','Freelance','Bills','Education','Subscriptions','Debt repayment','Other'];
  const today = () => {
    const d = new Date();
    return [d.getFullYear(),String(d.getMonth()+1).padStart(2,'0'),String(d.getDate()).padStart(2,'0')].join('-');
  };
  let schedules = [];
  let loading = true;
  let saving = false;
  let error = '';
  let notice = '';
  let form = { description:'', category:'Bills', kind:'expense', amount:'', frequency:'monthly', startDate:today() };

  onMount(load);
  async function load() {
    loading = true; error = '';
    try {
      const response = await fetch(API + '/api/recurring', { credentials:'include' });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'Could not load recurring schedules.');
      schedules = body;
    } catch (e) { error = e.message || 'Could not connect to the API.'; }
    finally { loading = false; }
  }

  async function createSchedule() {
    saving = true; error = ''; notice = '';
    try {
      const response = await fetch(API + '/api/recurring', {
        method:'POST', credentials:'include', headers:{'Content-Type':'application/json'},
        body:JSON.stringify({...form, amount:Number(form.amount)})
      });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'Could not create schedule.');
      schedules = [body,...schedules];
      form = { description:'', category:'Bills', kind:'expense', amount:'', frequency:'monthly', startDate:today() };
      notice = 'Recurring schedule saved. It will be added to your ledger when due.';
    } catch (e) { error = e.message; }
    finally { saving = false; }
  }

  async function setActive(item, active) {
    error = ''; notice = '';
    try {
      const response = await fetch(API + '/api/recurring/' + item.id + '/status', {
        method:'POST', credentials:'include', headers:{'Content-Type':'application/json'}, body:JSON.stringify({active})
      });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'Could not update schedule.');
      schedules = schedules.map(row => row.id === body.id ? body : row);
      notice = active ? 'Schedule resumed.' : 'Schedule paused.';
    } catch (e) { error = e.message; }
  }

  async function remove(item) {
    if (!confirm('Remove this recurring schedule? Existing transactions will remain in your ledger.')) return;
    try {
      const response = await fetch(API + '/api/recurring/' + item.id, {method:'DELETE',credentials:'include'});
      if (!response.ok) throw new Error('Could not remove schedule.');
      schedules = schedules.filter(row => row.id !== item.id);
      notice = 'Schedule removed. Existing ledger entries were kept.';
    } catch (e) { error = e.message; }
  }

  function money(value) {
    return new Intl.NumberFormat('en-KE',{style:'currency',currency:'KES',maximumFractionDigits:0}).format(value || 0);
  }
  function dateLabel(value) {
    return new Date(value + 'T00:00:00').toLocaleDateString('en-KE',{day:'numeric',month:'short',year:'numeric'});
  }
  function dueState(item) {
    if (!item.active) return 'Paused';
    return item.nextDue < today() ? 'Overdue' : item.nextDue === today() ? 'Due today' : 'Upcoming';
  }
  $: activeSchedules = schedules.filter(item => item.active).length;
  $: monthlyOutflow = schedules.filter(item => item.active && item.kind === 'expense' && item.frequency === 'monthly').reduce((sum,item) => sum + item.amount,0);
</script>

<svelte:head><title>Recurring payments — Ledger</title></svelte:head>

<div class="page-heading">
  <div><div class="eyebrow">STAY AHEAD OF YOUR BILLS</div><h1>Recurring payments</h1><p>Schedule regular income and expenses. Due entries are posted to your ledger automatically.</p></div>
</div>

{#if error}<div class="recurring-alert" role="alert">{error}<button on:click={load}>Retry</button></div>{/if}
{#if notice}<p class="recurring-notice" role="status"><CheckCircle2 size={15}/>{notice}</p>{/if}

<div class="recurring-summary">
  <article><span class="summary-icon"><Repeat2 size={18}/></span><small>Active schedules</small><strong>{activeSchedules}</strong></article>
  <article><span class="summary-icon bill-icon"><CalendarClock size={18}/></span><small>Scheduled monthly expenses</small><strong>{money(monthlyOutflow)}</strong></article>
</div>

<div class="recurring-layout">
  <section class="panel recurring-panel">
    <div class="recurring-panel-heading"><div><h2>Create a schedule</h2><p>Choose when this transaction should repeat.</p></div><Plus size={19}/></div>
    <form on:submit|preventDefault={createSchedule}>
      <label class="field"><span>Description</span><input bind:value={form.description} maxlength="200" required placeholder="e.g. House rent"/></label>
      <div class="recurring-form-grid">
        <label class="field"><span>Type</span><select bind:value={form.kind}><option value="expense">Expense</option><option value="income">Income</option></select></label>
        <label class="field"><span>Amount (KES)</span><input type="number" min="0.01" step="0.01" bind:value={form.amount} required placeholder="15000"/></label>
      </div>
      <label class="field"><span>Category</span><select bind:value={form.category}>{#each categories as category}<option value={category}>{category}</option>{/each}</select></label>
      <div class="recurring-form-grid">
        <label class="field"><span>Repeat</span><select bind:value={form.frequency}><option value="daily">Every day</option><option value="weekly">Every week</option><option value="monthly">Every month</option><option value="yearly">Every year</option></select></label>
        <label class="field"><span>First due date</span><input type="date" bind:value={form.startDate} required/></label>
      </div>
      <p class="recurring-help">The first entry is created on its due date, not when you save this schedule.</p>
      <button class="button primary recurring-submit" type="submit" disabled={saving}><Plus size={15}/>{saving ? 'Saving…' : 'Save schedule'}</button>
    </form>
  </section>

  <section class="panel recurring-panel schedule-list">
    <div class="recurring-panel-heading"><div><h2>Your schedules</h2><p>Manage upcoming bills and regular income.</p></div><span class="schedule-count">{schedules.length}</span></div>
    {#if loading}<div class="recurring-empty"><RefreshCw size={17}/> Loading schedules…</div>
    {:else if schedules.length === 0}<div class="recurring-empty">No recurring schedules yet. Add rent, salary or regular bills to get started.</div>
    {:else}
      {#each schedules as item}
        <article class="schedule-item">
          <div class="schedule-item-top">
            <div class="schedule-symbol" class:income-symbol={item.kind === 'income'}><Repeat2 size={17}/></div>
            <div class="schedule-info"><strong>{item.description}</strong><small>{item.category} · {item.frequency} · {item.kind}</small></div>
            <div class="schedule-amount" class:income-amount={item.kind === 'income'}>{item.kind === 'income' ? '+' : '−'}{money(item.amount)}</div>
          </div>
          <div class="schedule-item-bottom">
            <span class="due-label" class:due-overdue={dueState(item) === 'Overdue'} class:due-paused={!item.active}><CalendarClock size={13}/>{dueState(item)} · {dateLabel(item.nextDue)}</span>
            <div class="schedule-actions">
              <button class="schedule-action" aria-label={item.active ? 'Pause schedule' : 'Resume schedule'} title={item.active ? 'Pause' : 'Resume'} on:click={() => setActive(item,!item.active)}>{#if item.active}<Pause size={14}/>{:else}<Play size={14}/>{/if}</button>
              <button class="schedule-action delete-action" aria-label="Remove schedule" title="Remove" on:click={() => remove(item)}><Trash2 size={14}/></button>
            </div>
          </div>
        </article>
      {/each}
    {/if}
  </section>
</div>

<style>
  .recurring-summary{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px;margin:22px 0 16px}
  .recurring-summary article{display:grid;grid-template-columns:36px 1fr;column-gap:11px;align-items:center;padding:17px 19px;background:#fff;border:1px solid #e8edf2;border-radius:13px}
  .summary-icon{grid-row:span 2;display:grid;place-items:center;width:36px;height:36px;border-radius:10px;background:#eaf3ed;color:#56876d}.bill-icon{background:#f8eee8;color:#bd8b6e}
  .recurring-summary small{font-size:11px;color:#8993a0}.recurring-summary strong{font-size:20px;color:#29374a;margin-top:3px}
  .recurring-layout{display:grid;grid-template-columns:minmax(270px,.85fr) minmax(0,1.15fr);gap:16px}
  .recurring-panel{padding:21px}.recurring-panel-heading{display:flex;align-items:flex-start;justify-content:space-between;gap:12px;margin-bottom:19px}.recurring-panel-heading>svg{color:#6b987f}
  .recurring-panel-heading h2{font-size:15px;margin:0 0 5px;color:#344153}.recurring-panel-heading p{font-size:11px;color:#8993a0;margin:0}
  .recurring-panel .field{display:grid;gap:6px;margin-bottom:13px}.recurring-panel .field span{font-size:11px;font-weight:650;color:#667386}
  .recurring-panel input,.recurring-panel select{width:100%;box-sizing:border-box;min-height:39px;border:1px solid #e3e9e5;border-radius:9px;padding:9px 11px;color:#263447;background:white;font:inherit;font-size:12px}
  .recurring-form-grid{display:grid;grid-template-columns:1fr 1fr;gap:11px}
  .recurring-help{font-size:10px;line-height:1.5;color:#8993a0;margin:1px 0 14px}
  .recurring-submit{width:100%;display:flex;align-items:center;justify-content:center;gap:7px}
  .schedule-count{display:grid;place-items:center;min-width:26px;height:26px;padding:0 7px;border-radius:8px;background:#eef4ef;color:#57856d;font-size:11px;font-weight:700}
  .schedule-item{padding:16px 0;border-bottom:1px solid #eff2f4}.schedule-item:last-child{border-bottom:0;padding-bottom:1px}
  .schedule-item-top{display:flex;align-items:center;gap:10px}.schedule-symbol{display:grid;place-items:center;width:34px;height:34px;flex:0 0 34px;border-radius:10px;background:#f8eee8;color:#b98568}.schedule-symbol.income-symbol{background:#eaf3ed;color:#56876d}
  .schedule-info{display:grid;gap:4px;min-width:0;flex:1}.schedule-info strong{font-size:12px;color:#354256;overflow-wrap:anywhere}.schedule-info small{font-size:10px;color:#8993a0;text-transform:capitalize}
  .schedule-amount{font-size:12px;font-weight:700;color:#bd876b;white-space:nowrap}.schedule-amount.income-amount{color:#52876b}
  .schedule-item-bottom{display:flex;align-items:center;justify-content:space-between;gap:10px;margin:12px 0 0 44px}
  .due-label{display:flex;align-items:center;gap:5px;font-size:10px;color:#728071}.due-label.due-overdue{color:#b65d4d}.due-label.due-paused{color:#9aa2ad}
  .schedule-actions{display:flex;gap:5px}.schedule-action{display:grid;place-items:center;width:28px;height:28px;border:1px solid #e9edf0;border-radius:8px;background:white;color:#748091;cursor:pointer}.schedule-action:hover{background:#f5f8f5;color:#4e8467}.schedule-action.delete-action:hover{background:#fff5f2;color:#b65d4d}
  .recurring-empty{display:flex;justify-content:center;align-items:center;gap:8px;min-height:100px;color:#8993a0;text-align:center;font-size:12px;line-height:1.6}
  .recurring-alert{display:flex;justify-content:space-between;align-items:center;gap:10px;padding:12px 14px;background:#fff3f0;color:#a34d3f;border-radius:10px;font-size:12px}.recurring-alert button{border:0;background:transparent;color:inherit;text-decoration:underline;cursor:pointer}
  .recurring-notice{display:flex;align-items:center;gap:7px;color:#4e8b70;font-size:12px;margin:14px 0 0}
  @media(max-width:850px){.recurring-layout{grid-template-columns:1fr}}
  @media(max-width:560px){.recurring-summary{grid-template-columns:1fr}.recurring-panel{padding:17px}.recurring-form-grid{grid-template-columns:1fr;gap:0}.schedule-item-bottom{margin-left:0;align-items:flex-start}.schedule-amount{font-size:11px}}
</style>
