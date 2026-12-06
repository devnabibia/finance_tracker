<script>
  import { onMount } from 'svelte';
  import { Target, Plus, TrendingDown, Trash2, CalendarDays, CheckCircle2 } from 'lucide-svelte';

  const API = import.meta.env.PROD ? '' : (import.meta.env.VITE_API_URL || '');
  let goals = [];
  let debts = [];
  let loading = true;
  let busy = false;
  let error = '';
  let notice = '';
  let goalForm = { name: '', target: '', saved: '0', targetDate: '' };
  let debtForm = { name: '', creditor: '', amount: '', dueDate: '' };
  let contribution = {};
  let repayment = {};

  const money = value => new Intl.NumberFormat('en-KE', { style: 'currency', currency: 'KES', maximumFractionDigits: 0 }).format(value || 0);

  onMount(load);
  async function load() {
    loading = true; error = '';
    try {
      const [g,d] = await Promise.all([
        fetch(API + '/api/goals', { credentials: 'include' }),
        fetch(API + '/api/debts', { credentials: 'include' })
      ]);
      if (!g.ok || !d.ok) throw new Error('Could not load your savings and debt records.');
      goals = await g.json(); debts = await d.json();
    } catch (e) { error = e.message || 'Could not connect to the API.'; }
    finally { loading = false; }
  }

  async function createGoal() {
    busy = true; error = ''; notice = '';
    try {
      const response = await fetch(API + '/api/goals', { method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ...goalForm, target: Number(goalForm.target), saved: Number(goalForm.saved) }) });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'Could not create goal.');
      goals = [body, ...goals]; goalForm = { name: '', target: '', saved: '0', targetDate: '' }; notice = 'Savings goal created.';
    } catch (e) { error = e.message; }
    finally { busy = false; }
  }

  async function addContribution(goal) {
    const amount = Number(contribution[goal.id]);
    if (!amount || amount <= 0) return;
    busy = true; error = ''; notice = '';
    try {
      const response = await fetch(API + '/api/goals/' + goal.id + '/contributions', { method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ amount }) });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'Could not add contribution.');
      goals = goals.map(item => item.id === body.id ? body : item); contribution[goal.id] = ''; notice = 'Contribution saved.';
    } catch (e) { error = e.message; }
    finally { busy = false; }
  }

  async function deleteGoal(id) {
    if (!confirm('Delete this savings goal?')) return;
    try {
      const response = await fetch(API + '/api/goals/' + id, { method: 'DELETE', credentials: 'include' });
      if (!response.ok) throw new Error('Could not delete goal.');
      goals = goals.filter(item => item.id !== id);
    } catch (e) { error = e.message; }
  }

  async function createDebt() {
    busy = true; error = ''; notice = '';
    try {
      const response = await fetch(API + '/api/debts', { method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ...debtForm, amount: Number(debtForm.amount) }) });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'Could not add debt.');
      debts = [body, ...debts]; debtForm = { name: '', creditor: '', amount: '', dueDate: '' }; notice = 'Debt added.';
    } catch (e) { error = e.message; }
    finally { busy = false; }
  }

  async function payDebt(debt) {
    const amount = Number(repayment[debt.id]);
    if (!amount || amount <= 0) return;
    busy = true; error = ''; notice = '';
    try {
      const response = await fetch(API + '/api/debts/' + debt.id + '/payments', { method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ amount }) });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'Could not record repayment.');
      debts = debts.map(item => item.id === body.id ? body : item); repayment[debt.id] = ''; notice = 'Repayment recorded and added to your transactions.';
    } catch (e) { error = e.message; }
    finally { busy = false; }
  }

  async function deleteDebt(id) {
    if (!confirm('Delete this debt record?')) return;
    try {
      const response = await fetch(API + '/api/debts/' + id, { method: 'DELETE', credentials: 'include' });
      if (!response.ok) throw new Error('Could not delete debt.');
      debts = debts.filter(item => item.id !== id);
    } catch (e) { error = e.message; }
  }

  $: totalDebt = debts.reduce((sum, item) => sum + item.balance, 0);
  $: totalSaved = goals.reduce((sum, item) => sum + item.saved, 0);
</script>

<svelte:head><title>Goals & debts — Ledger</title></svelte:head>

<div class="page-heading">
  <div><div class="eyebrow">PLAN WITH PURPOSE</div><h1>Savings & debt</h1><p>Give your money a direction and track every step forward.</p></div>
</div>

{#if error}<div class="error-banner" role="alert">{error}<button on:click={load}>Retry</button></div>{/if}
{#if notice}<p class="finance-notice" role="status"><CheckCircle2 size={15}/>{notice}</p>{/if}

<div class="goal-summary-grid">
  <article class="goal-summary"><span class="goal-summary-icon"><Target size={18}/></span><span class="goal-summary-label">Total saved towards goals</span><strong>{money(totalSaved)}</strong><small>{goals.length} active {goals.length === 1 ? 'goal' : 'goals'}</small></article>
  <article class="goal-summary debt-summary"><span class="goal-summary-icon"><TrendingDown size={18}/></span><span class="goal-summary-label">Outstanding debt</span><strong>{money(totalDebt)}</strong><small>{debts.filter(item => item.balance > 0).length} outstanding records</small></article>
</div>

<div class="finance-feature-grid">
  <section class="panel finance-feature-panel">
    <div class="panel-heading"><div><h2>Create a savings goal</h2><p>Set a target and build towards it consistently.</p></div><Target size={20}/></div>
    <form on:submit|preventDefault={createGoal}>
      <label class="field"><span>Goal name</span><input bind:value={goalForm.name} required maxlength="120" placeholder="e.g. Emergency fund"/></label>
      <div class="finance-form-row">
        <label class="field"><span>Target (KES)</span><input type="number" min="1" step="0.01" bind:value={goalForm.target} required placeholder="50000"/></label>
        <label class="field"><span>Already saved (KES)</span><input type="number" min="0" step="0.01" bind:value={goalForm.saved} placeholder="0"/></label>
      </div>
      <label class="field"><span>Target date (optional)</span><input type="date" bind:value={goalForm.targetDate}/></label>
      <button class="button primary submit-button" type="submit" disabled={busy}><Plus size={15}/> Create goal</button>
    </form>
  </section>

  <section class="panel finance-feature-panel">
    <div class="panel-heading"><div><h2>Record a debt</h2><p>Track loans and repayments in one place.</p></div><TrendingDown size={20}/></div>
    <form on:submit|preventDefault={createDebt}>
      <label class="field"><span>Debt name</span><input bind:value={debtForm.name} required maxlength="120" placeholder="e.g. Personal loan"/></label>
      <div class="finance-form-row">
        <label class="field"><span>Creditor</span><input bind:value={debtForm.creditor} maxlength="120" placeholder="Bank, lender or person"/></label>
        <label class="field"><span>Amount (KES)</span><input type="number" min="1" step="0.01" bind:value={debtForm.amount} required placeholder="25000"/></label>
      </div>
      <label class="field"><span>Due date (optional)</span><input type="date" bind:value={debtForm.dueDate}/></label>
      <button class="button primary submit-button" type="submit" disabled={busy}><Plus size={15}/> Add debt</button>
    </form>
  </section>
</div>

<div class="finance-feature-grid finance-lists">
  <section class="panel finance-feature-panel">
    <div class="panel-heading"><div><h2>Your savings goals</h2><p>Contribute and watch your progress grow.</p></div><span class="feature-count">{goals.length}</span></div>
    {#if loading}<div class="empty-state">Loading goals…</div>
    {:else if goals.length === 0}<div class="empty-state">No goals yet. Create your first savings goal above.</div>
    {:else}
      {#each goals as goal}
        <article class="goal-item">
          <div class="goal-item-heading"><div><strong>{goal.name}</strong><small>{goal.targetDate ? 'Target · ' + goal.targetDate : 'No target date set'}</small></div><button class="delete-button visible-delete" aria-label="Delete goal" on:click={() => deleteGoal(goal.id)}><Trash2 size={15}/></button></div>
          <div class="goal-progress-label"><strong>{money(goal.saved)}</strong><span>of {money(goal.target)}</span><b>{Math.round(goal.progress)}%</b></div>
          <div class="progress-track goal-track"><span style={'width:' + Math.min(100,goal.progress) + '%'}></span></div>
          {#if goal.saved < goal.target}
            <form class="inline-action" on:submit|preventDefault={() => addContribution(goal)}>
              <input aria-label={'Contribution for ' + goal.name} type="number" min="0.01" max={goal.target-goal.saved} step="0.01" bind:value={contribution[goal.id]} placeholder="Contribution (KES)"/>
              <button class="button secondary small" type="submit" disabled={busy}>Add funds</button>
            </form>
          {:else}<p class="goal-complete"><CheckCircle2 size={14}/> Goal reached</p>{/if}
        </article>
      {/each}
    {/if}
  </section>

  <section class="panel finance-feature-panel">
    <div class="panel-heading"><div><h2>Debt overview</h2><p>Record repayments to keep balances current.</p></div><span class="feature-count">{debts.length}</span></div>
    {#if loading}<div class="empty-state">Loading debts…</div>
    {:else if debts.length === 0}<div class="empty-state">No debt records. Add a debt above to start tracking.</div>
    {:else}
      {#each debts as debt}
        <article class="goal-item debt-item">
          <div class="goal-item-heading"><div><strong>{debt.name}</strong><small>{debt.creditor || 'Creditor not specified'}{debt.dueDate ? ' · Due ' + debt.dueDate : ''}</small></div><button class="delete-button visible-delete" aria-label="Delete debt record" on:click={() => deleteDebt(debt.id)}><Trash2 size={15}/></button></div>
          <div class="goal-progress-label"><strong>{money(debt.balance)}</strong><span>remaining of {money(debt.originalAmount)}</span></div>
          <div class="progress-track debt-track"><span style={'width:' + (debt.originalAmount ? Math.min(100,(debt.originalAmount-debt.balance)/debt.originalAmount*100) : 0) + '%'}></span></div>
          {#if debt.balance > 0}
            <form class="inline-action" on:submit|preventDefault={() => payDebt(debt)}>
              <input aria-label={'Repayment for ' + debt.name} type="number" min="0.01" max={debt.balance} step="0.01" bind:value={repayment[debt.id]} placeholder="Repayment (KES)"/>
              <button class="button secondary small" type="submit" disabled={busy}>Record payment</button>
            </form>
          {:else}<p class="goal-complete"><CheckCircle2 size={14}/> Fully repaid</p>{/if}
        </article>
      {/each}
    {/if}
  </section>
</div>

<style>
  .goal-summary-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:15px;margin:24px 0 16px}
  .goal-summary{display:grid;grid-template-columns:34px 1fr;column-gap:12px;align-items:center;background:#fff;border:1px solid #e9edf2;border-radius:13px;padding:18px 20px}
  .goal-summary-icon{grid-row:span 3;display:grid;place-items:center;width:34px;height:34px;border-radius:10px;background:#e9f2ed;color:#4c886e}
  .debt-summary .goal-summary-icon{background:#f8ece7;color:#c48a6c}
  .goal-summary-label{font-size:11px;color:#8b95a4}.goal-summary strong{font-size:21px;color:#1f2a3c;margin:3px 0}.goal-summary small{font-size:10px;color:#9ca5b1}
  .finance-feature-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:16px}
  .finance-feature-panel{padding:21px 22px}.finance-feature-panel .panel-heading{margin-bottom:18px}.finance-feature-panel .panel-heading>svg{color:#7da58d}
  .finance-form-row{display:grid;grid-template-columns:1fr 1fr;gap:12px}.finance-feature-panel .field{margin-bottom:13px}
  .finance-feature-panel .field input{width:100%;box-sizing:border-box}.finance-feature-panel .submit-button{width:100%;margin-top:2px}
  .finance-lists{margin-top:16px}.feature-count{display:grid;place-items:center;min-width:25px;height:25px;padding:0 7px;border-radius:8px;background:#f0f4f1;color:#55866d;font-size:11px;font-weight:700}
  .goal-item{padding:17px 0;border-bottom:1px solid #f0f2f5}.goal-item:last-child{border-bottom:0;padding-bottom:2px}
  .goal-item-heading{display:flex;justify-content:space-between;align-items:flex-start;gap:10px}.goal-item-heading>div{display:grid;gap:5px;min-width:0}.goal-item-heading strong{font-size:12px;color:#39465a}.goal-item-heading small{font-size:10px;color:#9ca5b1}
  .visible-delete{opacity:1}.goal-progress-label{display:flex;align-items:baseline;gap:6px;margin-top:14px;color:#9ca5b1;font-size:10px}.goal-progress-label strong{color:#334258;font-size:13px}.goal-progress-label b{margin-left:auto;color:#4e8b70;font-size:11px}
  .goal-track{margin-top:8px;height:7px}.goal-track span{background:#79aa8e}.debt-track span{background:#d4a187}
  .inline-action{display:flex;gap:8px;margin-top:12px}.inline-action input{flex:1;min-width:0;height:34px;border:1px solid #e5e9ef;border-radius:8px;padding:0 10px;font-size:11px}
  .goal-complete{display:flex;align-items:center;gap:6px;color:#4e8b70;font-size:11px;margin:12px 0 0}
  .finance-notice{display:flex;align-items:center;gap:7px;color:#4e8b70;font-size:12px;margin:15px 0 0}
  @media(max-width:900px){.finance-feature-grid{grid-template-columns:1fr}}
  @media(max-width:560px){.goal-summary-grid{grid-template-columns:1fr}.finance-form-row{grid-template-columns:1fr;gap:0}.finance-feature-panel{padding:17px}.inline-action{flex-wrap:wrap}.inline-action input{flex-basis:100%}}
</style>
