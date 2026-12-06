<script>
  import { onMount } from 'svelte';
  import { Plus, Trash2, TrendingUp, TrendingDown, Wallet, Target, RefreshCw } from 'lucide-svelte';

  const API = import.meta.env.PROD ? '' : (import.meta.env.VITE_API_URL || '');
  const categories = ['Food & dining', 'Housing', 'Transport', 'Shopping', 'Health', 'Bills', 'Education', 'Entertainment', 'Other'];
  const monthNow = () => {
    const now = new Date();
    return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`;
  };

  let month = monthNow();
  let insights = { income: 0, expenses: 0, net: 0, byCategory: [], monthlyTrend: [] };
  let budgets = [];
  let loading = true;
  let saving = false;
  let error = '';
  let budgetForm = { category: 'Food & dining', limit: '' };

  $: maxCategorySpend = Math.max(1, ...insights.byCategory.map(item => item.amount || 0));
  $: monthLabel = new Date(month + '-01T00:00:00').toLocaleDateString('en-KE', { month: 'long', year: 'numeric' });

  onMount(loadPage);

  async function loadPage() {
    loading = true;
    error = '';
    try {
      const [insightResponse, budgetResponse] = await Promise.all([
        fetch(API + '/api/insights?month=' + encodeURIComponent(month), { credentials: 'include' }),
        fetch(API + '/api/budgets?month=' + encodeURIComponent(month), { credentials: 'include' })
      ]);
      const insightBody = await insightResponse.json();
      const budgetBody = await budgetResponse.json();
      if (!insightResponse.ok) throw new Error(insightBody.error || 'Could not load spending insights.');
      if (!budgetResponse.ok) throw new Error(budgetBody.error || 'Could not load budgets.');
      insights = insightBody;
      budgets = budgetBody;
    } catch (e) {
      error = e.message || 'Could not connect to the finance API.';
    } finally {
      loading = false;
    }
  }

  async function saveBudget() {
    if (!budgetForm.category || Number(budgetForm.limit) <= 0) return;
    saving = true;
    error = '';
    try {
      const response = await fetch(API + '/api/budgets', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ category: budgetForm.category, month, limit: Number(budgetForm.limit) })
      });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'Could not save budget.');
      budgetForm = { category: 'Food & dining', limit: '' };
      await loadPage();
    } catch (e) {
      error = e.message || 'Could not save budget.';
    } finally {
      saving = false;
    }
  }

  async function removeBudget(id) {
    if (!confirm('Remove this monthly budget?')) return;
    try {
      const response = await fetch(API + '/api/budgets/' + id, { method: 'DELETE', credentials: 'include' });
      if (!response.ok) {
        const body = await response.json();
        throw new Error(body.error || 'Could not remove budget.');
      }
      await loadPage();
    } catch (e) {
      error = e.message || 'Could not remove budget.';
    }
  }

  function money(value) {
    return new Intl.NumberFormat('en-KE', { style: 'currency', currency: 'KES', maximumFractionDigits: 0 }).format(value || 0);
  }

  function monthName(value) {
    return new Date(value + '-01T00:00:00').toLocaleDateString('en-KE', { month: 'short' });
  }
</script>

<section class="insights-page">
  <div class="insights-heading">
    <div>
      <span class="eyebrow">UNDERSTAND YOUR MONEY</span>
      <h2>Insights & budgets</h2>
      <p>See where your money goes and set limits that keep spending on track.</p>
    </div>
    <label class="month-control">Month <input type="month" bind:value={month} on:change={loadPage} /></label>
  </div>

  {#if error}<div class="insights-error" role="alert">{error}<button on:click={loadPage}>Retry</button></div>{/if}
  {#if loading}
    <div class="insights-loading"><RefreshCw size={18}/> Loading your financial insights…</div>
  {:else}
    <div class="insight-stats">
      <article class="insight-stat"><span><TrendingUp size={17}/> Income</span><strong>{money(insights.income)}</strong><small>{monthLabel}</small></article>
      <article class="insight-stat"><span><TrendingDown size={17}/> Expenses</span><strong>{money(insights.expenses)}</strong><small>{monthLabel}</small></article>
      <article class="insight-stat"><span><Wallet size={17}/> Net cash flow</span><strong class:negative={insights.net < 0}>{money(insights.net)}</strong><small>Income minus expenses</small></article>
    </div>

    <div class="insight-columns">
      <section class="insight-panel">
        <div class="panel-title"><div><h3>Spending by category</h3><p>Where your expenses went this month</p></div></div>
        {#if insights.byCategory.length === 0}
          <div class="insight-empty">No expenses recorded for this month yet.</div>
        {:else}
          <div class="category-bars">
            {#each insights.byCategory as item}
              <div class="category-row">
                <div class="category-meta"><strong>{item.category}</strong><span>{money(item.amount)} · {Math.round(item.share)}%</span></div>
                <div class="category-track"><span style={'width:' + Math.max(0, Math.min(100, item.amount / maxCategorySpend * 100)) + '%'}></span></div>
              </div>
            {/each}
          </div>
        {/if}
      </section>

      <section class="insight-panel">
        <div class="panel-title"><div><h3>Six-month trend</h3><p>Income compared with expenses</p></div></div>
        <div class="trend-chart">
          {#each insights.monthlyTrend as item}
            <div class="trend-month">
              <div class="trend-bars">
                <span class="trend-income" style={'height:' + Math.max(3, item.income / Math.max(1, ...insights.monthlyTrend.map(row => row.income), ...insights.monthlyTrend.map(row => row.expenses)) * 100) + '%'} title={'Income ' + money(item.income)}></span>
                <span class="trend-expense" style={'height:' + Math.max(3, item.expenses / Math.max(1, ...insights.monthlyTrend.map(row => row.income), ...insights.monthlyTrend.map(row => row.expenses)) * 100) + '%'} title={'Expenses ' + money(item.expenses)}></span>
              </div>
              <small>{monthName(item.month)}</small>
            </div>
          {/each}
        </div>
        <div class="trend-legend"><span><i class="legend-income"></i>Income</span><span><i class="legend-expense"></i>Expenses</span></div>
      </section>
    </div>

    <section class="insight-panel budgets-panel">
      <div class="panel-title">
        <div><h3>Monthly budgets</h3><p>Set a spending limit for each category. Your actual expenses update automatically.</p></div>
        <span class="budget-month"><Target size={15}/>{monthLabel}</span>
      </div>
      <form class="budget-form" on:submit|preventDefault={saveBudget}>
        <label><span>Category</span><select bind:value={budgetForm.category}>{#each categories as category}<option value={category}>{category}</option>{/each}</select></label>
        <label><span>Monthly limit (KES)</span><input type="number" min="1" step="0.01" bind:value={budgetForm.limit} placeholder="e.g. 15000" required /></label>
        <button class="button primary" type="submit" disabled={saving}><Plus size={16}/>{saving ? 'Saving…' : 'Save budget'}</button>
      </form>
      {#if budgets.length === 0}
        <div class="insight-empty">No budgets for this month yet. Add a category limit above to get started.</div>
      {:else}
        <div class="budget-list">
          {#each budgets as budget}
            <article class="budget-item">
              <div class="budget-top"><div><strong>{budget.category}</strong><small>{money(budget.spent)} spent of {money(budget.limit)}</small></div><button class="budget-delete" aria-label={'Remove ' + budget.category + ' budget'} on:click={() => removeBudget(budget.id)}><Trash2 size={16}/></button></div>
              <div class="budget-track" class:over={budget.percent > 100}><span style={'width:' + Math.min(100, Math.max(0, budget.percent)) + '%'}></span></div>
              <div class="budget-bottom"><span>{Math.round(budget.percent)}% used</span><strong class:over-text={budget.remaining < 0}>{budget.remaining >= 0 ? money(budget.remaining) + ' remaining' : money(Math.abs(budget.remaining)) + ' over budget'}</strong></div>
            </article>
          {/each}
        </div>
      {/if}
    </section>
  {/if}
</section>

<style>
  .insights-page { display: grid; gap: 22px; }
  .insights-heading { display:flex; align-items:flex-end; justify-content:space-between; gap:18px; }
  .insights-heading h2 { margin:7px 0 5px; font-size:25px; letter-spacing:-.7px; }
  .insights-heading p,.panel-title p { margin:0; color:#778293; font-size:13px; }
  .month-control { display:grid; gap:6px; color:#778293; font-size:11px; font-weight:700; text-transform:uppercase; letter-spacing:.06em; }
  .month-control input,.budget-form input,.budget-form select { border:1px solid #e3e9e5; border-radius:9px; padding:10px 12px; color:#263447; background:white; font:inherit; }
  .insight-stats { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); gap:15px; }
  .insight-stat,.insight-panel { background:white; border:1px solid #e8edf2; border-radius:15px; padding:20px; box-shadow:0 2px 8px rgba(24,39,56,.025); }
  .insight-stat { display:grid; gap:10px; }
  .insight-stat span { display:flex; align-items:center; gap:8px; color:#778293; font-size:12px; }
  .insight-stat strong { font-size:25px; letter-spacing:-.6px; color:#1d293b; }
  .insight-stat strong.negative { color:#b54d4d; }
  .insight-stat small { color:#929baa; font-size:11px; }
  .insight-columns { display:grid; grid-template-columns:1fr 1fr; gap:16px; }
  .panel-title { display:flex; justify-content:space-between; align-items:flex-start; gap:14px; margin-bottom:22px; }
  .panel-title h3 { margin:0 0 5px; font-size:15px; }
  .category-bars { display:grid; gap:17px; }
  .category-meta,.budget-top,.budget-bottom { display:flex; justify-content:space-between; gap:12px; align-items:center; }
  .category-meta { margin-bottom:8px; font-size:12px; }
  .category-meta strong,.budget-top strong { color:#344153; font-weight:650; }
  .category-meta span,.budget-top small,.budget-bottom { color:#778293; font-size:11px; }
  .category-track,.budget-track { height:8px; background:#eef2ef; border-radius:99px; overflow:hidden; }
  .category-track span { display:block; height:100%; background:#4d8a70; border-radius:99px; }
  .trend-chart { height:185px; display:flex; align-items:stretch; gap:10px; padding-top:10px; }
  .trend-month { flex:1; min-width:0; display:flex; flex-direction:column; align-items:center; justify-content:flex-end; gap:8px; }
  .trend-bars { height:150px; width:100%; display:flex; align-items:flex-end; justify-content:center; gap:4px; border-bottom:1px solid #e8edf2; }
  .trend-bars span { width:min(22px,38%); min-height:3px; border-radius:5px 5px 0 0; }
  .trend-income { background:#5d987b; }.trend-expense { background:#e3a36f; }
  .trend-month small { color:#8993a0; font-size:10px; }
  .trend-legend { display:flex; gap:16px; margin-top:14px; color:#778293; font-size:11px; }
  .trend-legend span { display:flex; align-items:center; gap:6px; }.trend-legend i,.budget-month svg { width:8px; height:8px; border-radius:50%; display:inline-block; background:#5d987b; }.trend-legend span+span i { background:#e3a36f; }
  .budget-month { display:flex; align-items:center; gap:7px; color:#778293; font-size:11px; white-space:nowrap; }
  .budget-form { display:grid; grid-template-columns:1fr 1fr auto; align-items:end; gap:12px; padding:16px; background:#f8faf8; border:1px solid #edf1ed; border-radius:12px; margin-bottom:18px; }
  .budget-form label { display:grid; gap:7px; color:#667386; font-size:11px; font-weight:650; }
  .budget-form .button { display:flex; align-items:center; justify-content:center; gap:7px; min-height:40px; padding:0 15px; }
  .budget-list { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:14px; }
  .budget-item { border:1px solid #edf0ee; border-radius:12px; padding:15px; }
  .budget-top { align-items:flex-start; margin-bottom:12px; }.budget-top div { display:grid; gap:5px; }
  .budget-delete { border:0; background:transparent; color:#98a2ae; cursor:pointer; padding:4px; }.budget-delete:hover { color:#b54d4d; }
  .budget-track { height:9px; }.budget-track span { display:block; height:100%; background:#5d987b; border-radius:99px; }.budget-track.over span { background:#cf765d; }
  .budget-bottom { margin-top:8px; }.budget-bottom strong { color:#4d8068; font-weight:650; }.budget-bottom strong.over-text { color:#b54d4d; }
  .insight-empty,.insights-loading { color:#8993a0; font-size:12px; padding:22px 4px; text-align:center; }
  .insights-loading { display:flex; justify-content:center; align-items:center; gap:9px; }
  .insights-error { display:flex; justify-content:space-between; align-items:center; padding:12px 15px; background:#fff3f0; color:#a34d3f; border-radius:10px; font-size:12px; }
  .insights-error button { border:0; background:transparent; color:inherit; text-decoration:underline; cursor:pointer; }
  @media(max-width:850px) { .insight-columns { grid-template-columns:1fr; } }
  @media(max-width:600px) { .insights-heading { align-items:flex-start; flex-direction:column; }.insight-stats { grid-template-columns:1fr; }.budget-form,.budget-list { grid-template-columns:1fr; }.budget-month { display:none; } }
</style>
