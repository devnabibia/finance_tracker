<script>
  import { onMount } from 'svelte';
  import { HeartPulse, TrendingUp, Wallet, ShieldCheck, RefreshCw, Lightbulb, CalendarDays } from 'lucide-svelte';

  const API = import.meta.env.PROD ? '' : (import.meta.env.VITE_API_URL || '');
  let health=null;
  let loading=true;
  let error='';
  onMount(load);
  async function load(){
    loading=true;error='';
    try{
      const response=await fetch(API+'/api/financial-health',{credentials:'include'});
      const body=await response.json();
      if(!response.ok) throw new Error(body.error || 'Could not calculate your financial health.');
      health=body;
    }catch(e){error=e.message || 'Could not connect to the API.'}
    finally{loading=false}
  }
  function money(value){return new Intl.NumberFormat('en-KE',{style:'currency',currency:'KES',maximumFractionDigits:0}).format(value||0)}
  function ratingTone(score){return score>=85?'excellent':score>=70?'good':score>=50?'fair':'attention'}
</script>

<svelte:head><title>Financial health — Ledger</title></svelte:head>

<div class="page-heading">
  <div><div class="eyebrow">YOUR FINANCIAL WELLBEING</div><h1>Financial health</h1><p>A practical snapshot of savings, budgets, debt and expected monthly spending.</p></div>
  <button class="button secondary" on:click={load} disabled={loading}><RefreshCw size={15}/> Refresh</button>
</div>

{#if error}<div class="health-alert" role="alert">{error}<button on:click={load}>Retry</button></div>{/if}
{#if loading}
  <div class="health-loading"><RefreshCw size={18}/> Reviewing your financial activity…</div>
{:else if health}
  <section class="health-overview">
    <div class="score-ring" class:excellent={ratingTone(health.score)==='excellent'} class:good={ratingTone(health.score)==='good'} class:fair={ratingTone(health.score)==='fair'} style={'--score:'+health.score+'%'}>
      <div><strong>{health.score}</strong><small>out of 100</small></div>
    </div>
    <div class="health-overview-copy">
      <span class="health-rating" class:excellent={ratingTone(health.score)==='excellent'} class:good={ratingTone(health.score)==='good'} class:fair={ratingTone(health.score)==='fair'}>{health.rating}</span>
      <h2>Your financial health snapshot</h2>
      <p>This score is based on your current month's savings rate, budget performance and outstanding debt compared with annualized monthly income.</p>
      <small>It is a budgeting guide, not a credit score or a measure of your full financial position.</small>
    </div>
    <span class="health-overview-icon"><HeartPulse size={25}/></span>
  </section>

  <div class="health-metrics">
    <article><span class="metric-icon savings-metric"><TrendingUp size={17}/></span><small>Savings rate</small><strong>{health.savingsRate.toFixed(1)}%</strong><p>Income less expenses</p></article>
    <article><span class="metric-icon budget-metric"><ShieldCheck size={17}/></span><small>Budget adherence</small><strong>{health.budgetAdherence.toFixed(0)}%</strong><p>{health.budgetCount ? 'Budgets within limits' : 'No budgets set yet'}</p></article>
    <article><span class="metric-icon debt-metric"><Wallet size={17}/></span><small>Debt / annualized income</small><strong>{health.debtToAnnualIncome.toFixed(1)}%</strong><p>Outstanding debt relative to income</p></article>
  </div>

  <section class="panel forecast-panel">
    <div class="health-panel-heading"><div><h2>Monthly spending forecast</h2><p>Projection based on your average daily spending so far this month.</p></div><span class="forecast-icon"><CalendarDays size={18}/></span></div>
    <div class="forecast-grid">
      <div><small>Spent so far</small><strong>{money(health.currentSpend)}</strong></div>
      <div><small>Projected month-end spend</small><strong>{money(health.projectedSpend)}</strong></div>
      <div><small>Days remaining</small><strong>{health.daysRemaining}</strong></div>
    </div>
    <div class="forecast-track"><span style={'width:'+Math.min(100,health.projectedSpend>0?health.currentSpend/health.projectedSpend*100:0)+'%'}></span></div>
    <p class="forecast-note">Projection assumes spending continues at the same average daily rate. It does not predict irregular or one-off payments.</p>
  </section>

  <section class="panel recommendations-panel">
    <div class="health-panel-heading"><div><h2>Suggested next steps</h2><p>Small actions that can improve your financial habits.</p></div><span class="recommendation-icon"><Lightbulb size={18}/></span></div>
    <ul>{#each health.recommendations as recommendation}<li>{recommendation}</li>{/each}</ul>
  </section>
{/if}

<style>
  .health-overview{display:flex;align-items:center;gap:24px;padding:24px;margin:22px 0 16px;background:#fff;border:1px solid #e8edf2;border-radius:15px}
  .score-ring{--score:0%;width:116px;height:116px;flex:0 0 116px;border-radius:50%;display:grid;place-items:center;background:conic-gradient(#5d987b var(--score),#edf1ed 0)}
  .score-ring>div{width:91px;height:91px;border-radius:50%;background:#fff;display:grid;align-content:center;justify-items:center;gap:2px}.score-ring strong{font-size:29px;color:#2f4f3e}.score-ring small{font-size:9px;color:#8993a0}
  .score-ring.fair{background:conic-gradient(#d4a16d var(--score),#edf1ed 0)}.score-ring:not(.excellent):not(.good):not(.fair){background:conic-gradient(#c87966 var(--score),#edf1ed 0)}
  .health-overview-copy{flex:1;min-width:0}.health-rating{display:inline-flex;padding:5px 9px;border-radius:20px;background:#f8eee8;color:#ae755a;font-size:10px;font-weight:700}.health-rating.excellent,.health-rating.good{background:#eaf3ed;color:#4e8568}.health-rating.fair{background:#fbf3e7;color:#a77d42}
  .health-overview-copy h2{font-size:17px;color:#344153;margin:10px 0 6px}.health-overview-copy p{font-size:11px;color:#748091;line-height:1.6;margin:0 0 6px}.health-overview-copy>small{font-size:10px;color:#9aa3ad}.health-overview-icon{color:#77a188}
  .health-metrics{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:13px;margin-bottom:16px}.health-metrics article{display:grid;grid-template-columns:34px 1fr;column-gap:10px;align-items:center;padding:16px;background:#fff;border:1px solid #e8edf2;border-radius:13px}
  .metric-icon{grid-row:span 3;display:grid;place-items:center;width:34px;height:34px;border-radius:10px}.savings-metric{background:#eaf3ed;color:#4e8568}.budget-metric{background:#edf2f8;color:#6885a3}.debt-metric{background:#f8eee8;color:#b98568}
  .health-metrics small{font-size:10px;color:#8993a0}.health-metrics strong{font-size:18px;color:#344153;margin:3px 0}.health-metrics p{font-size:9px;color:#9aa3ad;margin:0}
  .forecast-panel,.recommendations-panel{padding:21px;margin-bottom:15px}.health-panel-heading{display:flex;justify-content:space-between;align-items:flex-start;gap:12px;margin-bottom:18px}.health-panel-heading h2{font-size:15px;color:#344153;margin:0 0 5px}.health-panel-heading p{font-size:11px;color:#8993a0;margin:0}
  .forecast-icon,.recommendation-icon{display:grid;place-items:center;width:34px;height:34px;border-radius:10px;background:#edf4ef;color:#58866e}
  .forecast-grid{display:grid;grid-template-columns:repeat(3,1fr);gap:15px}.forecast-grid div{display:grid;gap:6px}.forecast-grid small{font-size:10px;color:#8993a0}.forecast-grid strong{font-size:17px;color:#344153}
  .forecast-track{height:8px;background:#edf1ed;border-radius:99px;overflow:hidden;margin-top:18px}.forecast-track span{display:block;height:100%;background:#65977a;border-radius:99px}.forecast-note{font-size:10px;color:#929ba7;line-height:1.5;margin:10px 0 0}
  .recommendations-panel ul{margin:0;padding-left:18px;display:grid;gap:10px;color:#657386;font-size:11px;line-height:1.6}
  .health-loading{display:flex;align-items:center;justify-content:center;gap:9px;min-height:180px;color:#8993a0;font-size:12px}.health-alert{display:flex;justify-content:space-between;padding:12px 14px;background:#fff3f0;color:#a34d3f;border-radius:10px;font-size:12px}.health-alert button{border:0;background:transparent;color:inherit;text-decoration:underline;cursor:pointer}
  @media(max-width:700px){.health-overview{align-items:flex-start;flex-wrap:wrap}.health-overview-icon{display:none}.health-metrics{grid-template-columns:1fr}.forecast-grid{grid-template-columns:1fr 1fr}}
  @media(max-width:480px){.health-overview{padding:17px;gap:16px}.score-ring{width:90px;height:90px;flex-basis:90px}.score-ring>div{width:70px;height:70px}.score-ring strong{font-size:23px}.forecast-panel,.recommendations-panel{padding:17px}}
</style>
