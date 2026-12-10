<script>
  import { onMount } from 'svelte';
  import Insights from './Insights.svelte';
  import Goals from './Goals.svelte';
  import Recurring from './Recurring.svelte';
  import MpesaImport from './MpesaImport.svelte';
  import NetWorth from './NetWorth.svelte';
  import FinancialHealth from './FinancialHealth.svelte';
  import Bills from './Bills.svelte';
  import { Wallet, LayoutDashboard, ArrowLeftRight, ChartNoAxesCombined, Settings, Plus, Search, Bell, ArrowUpRight, ArrowDownRight, MoreHorizontal, CalendarDays, Download, X, Check, Trash2, ChevronDown, Target, Repeat2, FileSpreadsheet, Landmark, HeartPulse, ReceiptText } from 'lucide-svelte';

  // Production requests use the Vercel same-origin /api rewrite so session cookies
  // are first-party. Local development can still use VITE_API_URL when provided.
  const API = import.meta.env.PROD ? '' : (import.meta.env.VITE_API_URL || '');
  let active = 'Overview';
  let authenticated = false;
  let authChecking = true;
  let authMode = 'login';
  let authBusy = false;
  let authError = '';
  let authNotice = '';
  let resetCode = '';
  let resetPassword = '';
  let authForm = { name: '', email: '', password: '' };
  let currentUser = null;
  let currentTime = new Date();
  let summary = { balance: 0, income: 0, expenses: 0, savingsRate: 0, monthlyIncome: 0, monthlySpend: 0 };
  let transactions = [];
  let loading = true;
  let error = '';
  let query = '';
  let showModal = false;
  let saving = false;
  let form = { description: '', category: 'Food & dining', kind: 'expense', amount: '', currency: 'KES', exchangeRateToKes: '1', date: localDateInput() };

  const nav = [
    { label: 'Overview', icon: LayoutDashboard },
    { label: 'Transactions', icon: ArrowLeftRight },
    { label: 'Insights', icon: ChartNoAxesCombined },
    { label: 'Goals & debt', icon: Target },
    { label: 'Recurring', icon: Repeat2 },
    { label: 'M-Pesa import', icon: FileSpreadsheet },
    { label: 'Net worth', icon: Landmark },
    { label: 'Financial health', icon: HeartPulse },
    { label: 'Bill reminders', icon: ReceiptText }
  ];
  const categories = ['Food & dining','Housing','Transport','Shopping','Health','Salary','Freelance','Bills','Other'];
  $: filtered = transactions.filter(t => (t.description + ' ' + t.category).toLowerCase().includes(query.toLowerCase()));
  $: monthLabel = currentTime.toLocaleDateString('en-US', { month: 'long', year: 'numeric' });
  $: greeting = currentTime.getHours() >= 5 && currentTime.getHours() < 12 ? 'Good morning' : currentTime.getHours() >= 12 && currentTime.getHours() < 17 ? 'Good afternoon' : 'Good evening';
  $: firstName = currentUser?.name?.trim().split(/\s+/)[0] || 'there';
  $: userInitials = (currentUser?.name || currentUser?.email || 'U').trim().split(/\s+/).map(part => part[0]).join('').slice(0, 2).toUpperCase();
  $: spentPercent = summary.monthlyIncome ? Math.min(100, Math.round(summary.monthlySpend / summary.monthlyIncome * 100)) : 0;
  $: maxAmount = Math.max(1, ...transactions.slice(0,7).map(t => t.amount));
  $: monthTransactions = transactions.filter(t => String(t.date || '').slice(0,7) === localDateInput().slice(0,7));
  $: categoryTotals = Object.entries(monthTransactions.filter(t => t.kind === 'expense').reduce((acc,t) => { const key=t.category || 'Other'; acc[key]=(acc[key] || 0) + Number(t.amountKes ?? t.amount ?? 0); return acc; },{})).sort((a,b) => b[1]-a[1]).slice(0,5);
  $: maxCategoryTotal = Math.max(1,...categoryTotals.map(item=>item[1]));


  onMount(() => {
    checkSession();
    const clock = setInterval(() => currentTime = new Date(), 60_000);
    return () => clearInterval(clock);
  });
  async function checkSession() {
    try {
      const response = await fetch(API + '/api/auth/me', { credentials: 'include' });
      if (response.ok) { currentUser = await response.json(); authenticated = true; await loadData(); }
    } catch (_) {}
    finally { authChecking = false; }
  }
  async function submitAuth() {
    authBusy = true; authError = '';
    try {
      const endpoint = authMode === 'register' ? '/api/auth/register' : '/api/auth/login';
      const response = await fetch(API + endpoint, { method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(authForm) });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'Authentication failed');
      currentUser = body; authenticated = true; authForm = { name: '', email: '', password: '' }; await loadData();
    } catch (e) { authError = e.message || 'Could not connect to the server.'; }
    finally { authBusy = false; }
  }

  async function requestPasswordReset() {
    authBusy = true; authError = ''; authNotice = '';
    try {
      const response = await fetch(API + '/api/auth/forgot-password', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ email: authForm.email }) });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'Could not request a reset code.');
      authNotice = body.message || 'If an account exists for that email, a reset code has been sent.';
      authMode = 'reset';
    } catch (e) { authError = e.message || 'Could not connect to the server.'; }
    finally { authBusy = false; }
  }
  async function completePasswordReset() {
    authBusy = true; authError = ''; authNotice = '';
    try {
      const response = await fetch(API + '/api/auth/reset-password', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ email: authForm.email, code: resetCode, password: resetPassword }) });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'Could not reset password.');
      authMode = 'login'; authForm.password = ''; resetCode = ''; resetPassword = '';
      authNotice = body.message || 'Password reset. Please sign in.';
    } catch (e) { authError = e.message || 'Could not connect to the server.'; }
    finally { authBusy = false; }
  }
  async function logout() {
    await fetch(API + '/api/auth/logout', { method: 'POST', credentials: 'include' });
    authenticated = false; currentUser = null; transactions = [];
  }

  async function loadData() {
    loading = true; error = '';
    try {
      const [s, t] = await Promise.all([fetch(API + '/api/summary', { credentials: 'include' }), fetch(API + '/api/transactions', { credentials: 'include' })]);
      if (!s.ok || !t.ok) throw new Error('The API did not respond. Start the Go server and try again.');
      summary = await s.json(); transactions = await t.json();
    } catch (e) { error = e.message || 'Could not connect to the finance API.'; }
    finally { loading = false; }
  }
  function localDateInput(date = new Date()) {
    const year = date.getFullYear();
    const month = String(date.getMonth() + 1).padStart(2, '0');
    const day = String(date.getDate()).padStart(2, '0');
    return `${year}-${month}-${day}`;
  }

  function money(value) {
    return new Intl.NumberFormat('en-KE', { style: 'currency', currency: 'KES', maximumFractionDigits: 0 }).format(value || 0);
  }
  function dateLabel(value) {
    return new Date(value + 'T00:00:00').toLocaleDateString('en-US', { month: 'short', day: 'numeric' });
  }
  async function addTransaction() {
    if (!form.description.trim() || Number(form.amount) <= 0) return;
    saving = true;
    try {
      const response = await fetch(API + '/api/transactions', { method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ...form, amount: Number(form.amount), exchangeRateToKes: Number(form.exchangeRateToKes) }) });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'Could not save transaction');
      showModal = false; form = { description: '', category: 'Food & dining', kind: 'expense', amount: '', currency: 'KES', exchangeRateToKes: '1', date: localDateInput() };
      await loadData();
    } catch (e) { error = e.message; }
    finally { saving = false; }
  }
  async function removeTransaction(id) {
    if (!confirm('Delete this transaction?')) return;
    try { const res = await fetch(API + '/api/transactions/' + id, { method: 'DELETE', credentials: 'include' }); if (!res.ok) throw new Error('Delete failed'); await loadData(); }
    catch (e) { error = e.message; }
  }
  function exportCSV() {
    const rows = [['Date','Description','Category','Type','Amount','Currency','Rate to KES','KES equivalent'], ...filtered.map(t => [t.date,t.description,t.category,t.kind,t.amount,t.currency || 'KES',t.exchangeRateToKes || 1,t.amountKes ?? t.amount])];
    const csv = rows.map(row => row.map(v => '"' + String(v).replaceAll('"','""') + '"').join(',')).join('\n');
    const url = URL.createObjectURL(new Blob([csv], { type: 'text/csv;charset=utf-8;' }));
    const link = document.createElement('a');
    link.href = url;
    link.download = 'ledger-transactions.csv';
    link.hidden = true;
    document.body.appendChild(link);
    link.click();
    link.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
</script>

<svelte:head><title>Ledger — Your money, in focus</title></svelte:head>

<div class="auth-screen" hidden={!authChecking && authenticated}>
  {#if authChecking}
    <div class="auth-card"><h1>Loading your workspace…</h1></div>
  {:else if !authenticated}
    <form class="auth-card" on:submit|preventDefault={submitAuth}>
      <div class="auth-brand"><span class="brand-mark"><Wallet size={21}/></span><span>ledger<span class="brand-dot">.</span></span></div>
      <span class="eyebrow">YOUR PERSONAL FINANCE SPACE</span>
      <h1>{authMode === 'register' ? 'Create your account' : authMode === 'forgot' ? 'Forgot your password?' : authMode === 'reset' ? 'Enter your reset code' : 'Welcome back'}</h1>
      <p class="auth-subtitle">{authMode === 'reset' ? 'Enter the six-digit code sent to your email and choose a new password.' : authMode === 'forgot' ? 'We’ll email you a six-digit code to reset your password.' : 'Your financial records are private to your account.'}</p>
      {#if authMode === 'register'}
        <label class="field"><span>Full name</span><input bind:value={authForm.name} autocomplete="name" minlength="2" maxlength="100" required placeholder="Your name"/></label>
      {/if}
      <label class="field"><span>Email address</span><input type="email" bind:value={authForm.email} autocomplete="email" required placeholder="you@example.com" disabled={authMode === 'reset'}/></label>
      {#if authMode === 'login' || authMode === 'register'}
        <label class="field"><span>Password</span><input type="password" bind:value={authForm.password} autocomplete={authMode === 'register' ? 'new-password' : 'current-password'} minlength={authMode === 'register' ? 12 : 1} maxlength="72" required placeholder={authMode === 'register' ? 'At least 12 characters' : 'Your password'}/></label>
      {:else if authMode === 'reset'}
        <label class="field"><span>Six-digit code</span><input bind:value={resetCode} inputmode="numeric" autocomplete="one-time-code" pattern="[0-9]{6}" minlength="6" maxlength="6" required placeholder="000000"/></label>
        <label class="field"><span>New password</span><input type="password" bind:value={resetPassword} autocomplete="new-password" minlength="12" maxlength="72" required placeholder="At least 12 characters"/></label>
      {/if}
      {#if authNotice}<p class="auth-subtitle" role="status">{authNotice}</p>{/if}
      {#if authError}<p class="form-error">{authError}</p>{/if}
      {#if authMode === 'forgot'}
        <button class="button primary auth-submit" type="button" disabled={authBusy} on:click={requestPasswordReset}>{authBusy ? 'Sending…' : 'Send six-digit code'}</button>
      {:else if authMode === 'reset'}
        <button class="button primary auth-submit" type="button" disabled={authBusy} on:click={completePasswordReset}>{authBusy ? 'Resetting…' : 'Reset password'}</button>
      {:else}
        <button class="button primary auth-submit" type="submit" disabled={authBusy}>{authBusy ? 'Please wait…' : authMode === 'register' ? 'Create account' : 'Sign in'}</button>
      {/if}
      {#if authMode === 'login'}
        <p class="auth-switch"><button type="button" on:click={() => { authMode = 'forgot'; authError = ''; authNotice = ''; }}>Forgot password?</button></p>
      {/if}
      <p class="auth-switch">{authMode === 'register' ? 'Already have an account?' : authMode === 'login' ? 'New to Ledger?' : 'Remembered your password?'} <button type="button" on:click={() => { authMode = authMode === 'register' || authMode === 'forgot' || authMode === 'reset' ? 'login' : 'register'; authError = ''; authNotice = ''; }}>{authMode === 'register' || authMode === 'forgot' || authMode === 'reset' ? 'Sign in' : 'Create an account'}</button></p>
    </form>
  {/if}
</div>
{#if authenticated}
<div class="app-shell">
  <aside class="sidebar">
    <a class="brand" href="/" aria-label="Ledger home"><span class="brand-mark"><Wallet size={21}/></span><span>ledger<span class="brand-dot">.</span></span></a>
    <div class="workspace"><span class="avatar">{userInitials}</span><span class="workspace-copy"><strong>Personal workspace</strong><small>Free plan</small></span><ChevronDown size={15}/></div>
    <p class="nav-caption">WORKSPACE</p>
    <nav>
      {#each nav as item}
        <button class:active={active === item.label} class="nav-item" on:click={() => active = item.label}>
          <svelte:component this={item.icon} size={18}/><span>{item.label}</span>
          {#if item.label === 'Transactions'}<span class="nav-count">{transactions.length}</span>{/if}
        </button>
      {/each}
    </nav>
    <div class="sidebar-bottom">
      <div class="upgrade-card"><div class="upgrade-icon">✦</div><strong>Make your money work</strong><p>Build better habits with a clear monthly plan.</p><button on:click={() => active = 'Insights'}>Explore insights <ArrowUpRight size={14}/></button></div>
      <button class="nav-item muted" on:click={logout}><Settings size={18}/><span>Sign out</span></button>
      <div class="profile"><div class="avatar profile-avatar">{userInitials}</div><div class="profile-copy"><strong>{currentUser?.name || "Your account"}</strong><small>{currentUser?.email || "Personal account"}</small></div><MoreHorizontal size={18}/></div>
    </div>
  </aside>

  <main class="main">
    <header class="topbar">
      <div class="breadcrumb"><span>Workspace</span><span class="crumb-slash">/</span><strong>{active}</strong></div>
      <div class="top-actions"><span class="secure"><span></span> Private workspace</span><button class="icon-button" aria-label="Notifications"><Bell size={18}/><i></i></button><div class="top-avatar">{userInitials}</div></div>
    </header>

    <section class="content">
      {#if error}<div class="error-banner">{error}<button on:click={loadData}>Retry</button></div>{/if}
      {#if active === 'Insights'}
        <Insights />
      {:else if active === 'Goals & debt'}
        <Goals />
      {:else if active === 'Recurring'}
        <Recurring />
      {:else if active === 'M-Pesa import'}
        <MpesaImport />
      {:else if active === 'Net worth'}
        <NetWorth />
      {:else if active === 'Financial health'}
        <FinancialHealth />
      {:else if active === 'Bill reminders'}
        <Bills />
      {:else}
      <div class="page-heading">
        <div><div class="eyebrow">YOUR FINANCIAL OVERVIEW</div><h1>{greeting}, {firstName} <span>✦</span></h1><p>Here's what's happening with your money.</p></div>
        <div class="heading-actions"><button class="button secondary" on:click={exportCSV}><Download size={16}/> Export</button><button class="button primary" on:click={() => showModal = true}><Plus size={17}/> Add transaction</button></div>
      </div>

      <div class="period-row"><div class="period-pill"><CalendarDays size={15}/>{monthLabel}<ChevronDown size={14}/></div><span class="updated">Updated just now <span class="live-dot"></span></span></div>

      <div class="stat-grid">
        <article class="stat-card balance-card"><div class="stat-top"><span>Total balance</span><span class="stat-icon balance-icon"><Wallet size={17}/></span></div><div class="stat-value">{money(summary.balance)}</div><div class="stat-foot"><span class="trend positive"><ArrowUpRight size={14}/> Your net position</span><span class="stat-note">Across all activity</span></div><div class="balance-spark"><span></span><span></span><span></span><span></span><span></span><span></span><span></span><span></span><span></span><span></span><span></span><span></span></div></article>
        <article class="stat-card"><div class="stat-top"><span>Income</span><span class="stat-icon income-icon"><ArrowDownRight size={17}/></span></div><div class="stat-value">{money(summary.income)}</div><div class="stat-foot"><span class="trend positive"><ArrowUpRight size={14}/> Total received</span><span class="stat-note">All time</span></div><div class="mini-bars income-bars"><i style="height:35%"></i><i style="height:48%"></i><i style="height:40%"></i><i style="height:68%"></i><i style="height:54%"></i><i style="height:80%"></i><i style="height:65%"></i><i style="height:100%"></i></div></article>
        <article class="stat-card"><div class="stat-top"><span>Expenses</span><span class="stat-icon expense-icon"><ArrowUpRight size={17}/></span></div><div class="stat-value">{money(summary.expenses)}</div><div class="stat-foot"><span class="trend neutral">Total outflow</span><span class="stat-note">All time</span></div><div class="mini-bars expense-bars"><i style="height:38%"></i><i style="height:64%"></i><i style="height:48%"></i><i style="height:75%"></i><i style="height:45%"></i><i style="height:88%"></i><i style="height:60%"></i><i style="height:72%"></i></div></article>
        <article class="stat-card"><div class="stat-top"><span>Savings rate</span><span class="stat-icon savings-icon"><ChartNoAxesCombined size={17}/></span></div><div class="stat-value">{Math.round(summary.savingsRate)}<small>%</small></div><div class="stat-foot"><span class="trend positive">Income minus expenses</span><span class="stat-note">Overall</span></div><div class="savings-track"><span style={'width:' + Math.max(0,Math.min(100,summary.savingsRate)) + '%'}></span></div></article>
      </div>

      <div class="section-grid">
        <section class="panel spending-panel">
          <div class="panel-heading"><div><h2>Monthly cash flow</h2><p>Income and spending this month</p></div><button class="more-button"><MoreHorizontal size={20}/></button></div>
          <div class="cashflow-total"><strong>{money(summary.monthlyIncome - summary.monthlySpend)}</strong><span class="cashflow-label">Net cash flow</span></div>
          <div class="flow-legend"><span><i class="legend-income"></i>Income <strong>{money(summary.monthlyIncome)}</strong></span><span><i class="legend-expense"></i>Expenses <strong>{money(summary.monthlySpend)}</strong></span></div>
          <div class="flow-visual"><div class="flow-line"></div><div class="flow-columns"><div class="flow-column"><div class="flow-bar income-bar" style={'height:' + Math.max(14,Math.min(100,summary.monthlyIncome/(Math.max(1,summary.monthlyIncome,summary.monthlySpend))*100)) + '%'}></div><small>Income</small></div><div class="flow-column"><div class="flow-bar expense-bar" style={'height:' + Math.max(14,Math.min(100,summary.monthlySpend/(Math.max(1,summary.monthlyIncome,summary.monthlySpend))*100)) + '%'}></div><small>Expenses</small></div></div></div>
          <div class="spending-foot"><span>You're using <strong>{spentPercent}%</strong> of this month's income</span><div class="progress-track"><span style={'width:' + spentPercent + '%'}></span></div></div>
        </section>

        <section class="panel transactions-panel">
          <div class="panel-heading"><div><h2>Recent transactions</h2><p>Your latest money movements</p></div><button class="text-link" on:click={() => active = 'Transactions'}>View all <ArrowUpRight size={14}/></button></div>
          <div class="transaction-list">
            {#if loading}<div class="empty-state">Loading your transactions…</div>
            {:else if transactions.length === 0}<div class="empty-state">No transactions yet. Add your first one.</div>
            {:else}
              {#each transactions.slice(0,5) as t}
                <div class="transaction-row"><div class="transaction-symbol" class:income-symbol={t.kind==='income'}>{#if t.kind==='income'}<ArrowDownRight size={17}/>{:else}<ArrowUpRight size={17}/>{/if}</div><div class="transaction-info"><strong>{t.description}</strong><span>{t.category} · {dateLabel(t.date)}</span></div><div class="transaction-amount" class:positive-amount={t.kind==='income'}>{t.kind==='income'?'+':'−'}{money(t.amountKes ?? t.amount)}
              {#if t.currency && t.currency !== 'KES'}<small class="muted">{new Intl.NumberFormat('en-KE',{style:'currency',currency:t.currency,maximumFractionDigits:2}).format(t.amount)} · rate {t.exchangeRateToKes} KES</small>{/if}</div></div>
              {/each}
            {/if}
          </div>
        </section>
      </div>

      <section class="panel category-panel">
        <div class="panel-heading"><div><h2>Where your money goes</h2><p>Top spending categories this month, in KES equivalent</p></div><span class="category-period">{monthLabel}</span></div>
        {#if categoryTotals.length === 0}
          <div class="empty-state">Your spending categories will appear here after you add expenses this month.</div>
        {:else}
          <div class="category-bars">
            {#each categoryTotals as item}
              <div class="category-bar-row"><div class="category-bar-label"><strong>{item[0]}</strong><span>{money(item[1])}</span></div><div class="category-bar-track"><span style={'width:' + Math.max(3,item[1]/maxCategoryTotal*100) + '%'}></span></div></div>
            {/each}
          </div>
        {/if}
      </section>

      <section class="panel all-transactions">
        <div class="panel-heading"><div><h2>All transactions</h2><p>Keep track of every shilling</p></div><div class="table-actions"><label class="search-box"><Search size={16}/><input bind:value={query} placeholder="Search transactions…"/></label><button class="button secondary small" on:click={exportCSV}><Download size={15}/> CSV</button></div></div>
        <div class="table-wrap"><table><thead><tr><th>TRANSACTION</th><th>CATEGORY</th><th>DATE</th><th>TYPE</th><th class="amount-head">AMOUNT</th><th></th></tr></thead><tbody>
          {#each filtered as t}
            <tr><td><div class="table-description"><span class="table-icon">{t.kind==='income'?'↙':'↗'}</span><strong>{t.description}</strong></div></td><td><span class="category-tag">{t.category}</span></td><td class="date-cell">{dateLabel(t.date)}</td><td><span class="type-tag" class:income-tag={t.kind==='income'}>{t.kind}</span></td><td class="amount-cell" class:positive-amount={t.kind==='income'}>{t.kind==='income'?'+':'−'}{money(t.amount)}</td><td><button class="delete-button" aria-label="Delete transaction" on:click={() => removeTransaction(t.id)}><Trash2 size={15}/></button></td></tr>
          {/each}
          {#if filtered.length === 0}<tr><td colspan="6" class="empty-table">Nothing matches your search.</td></tr>{/if}
        </tbody></table></div>
      </section>
      <footer class="page-footer"><span>© 2026 Ledger. Your money, your clarity.</span><span><span class="footer-dot"></span> Data stored locally in your finance database</span></footer>
      {/if}
    </section>
  </main>
</div>
{/if}

{#if showModal && authenticated}
  <div class="modal-backdrop" role="presentation" on:click={(e) => e.target === e.currentTarget && (showModal = false)}>
    <form class="transaction-modal" on:submit|preventDefault={addTransaction}>
      <div class="modal-heading"><div><span class="eyebrow">NEW ENTRY</span><h2>Add transaction</h2></div><button type="button" class="icon-button" aria-label="Close" on:click={() => showModal = false}><X size={19}/></button></div>
      <div class="kind-toggle"><button type="button" class:chosen={form.kind==='expense'} on:click={() => form.kind='expense'}>Expense</button><button type="button" class:chosen={form.kind==='income'} on:click={() => form.kind='income'}>Income</button></div>
      <label class="field"><span>Description</span><input bind:value={form.description} placeholder="e.g. Weekly groceries" required maxlength="120"/></label>
      <label class="field"><span>Amount</span><input type="number" min="0.01" step="0.01" bind:value={form.amount} placeholder="0.00" required/></label>
      <label class="field"><span>Currency</span><select bind:value={form.currency} on:change={() => form.exchangeRateToKes = form.currency === 'KES' ? '1' : ''}><option value="KES">KES — Kenyan shilling</option><option value="USD">USD — US dollar</option><option value="EUR">EUR — Euro</option><option value="GBP">GBP — Pound sterling</option></select></label>
      {#if form.currency !== 'KES'}
        <label class="field"><span>Exchange rate (1 {form.currency} to KES)</span><input type="number" min="0.000001" step="0.000001" bind:value={form.exchangeRateToKes} placeholder="Enter current rate" required/><small>Enter the rate used for this transaction. Dashboard totals are converted to KES.</small></label>
      {/if}
      <label class="field"><span>Category</span><select bind:value={form.category}>{#each categories as category}<option>{category}</option>{/each}</select></label>
      <label class="field"><span>Date</span><input type="date" bind:value={form.date} required/></label>
      {#if error}<p class="form-error">{error}</p>{/if}
      <button class="button primary submit-button" type="submit" disabled={saving}>{saving?'Saving…': 'Save transaction'} <Check size={16}/></button>
    </form>
  </div>
{/if}
