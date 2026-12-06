<script>
  import { onMount } from 'svelte';
  import { Building2, CarFront, BriefcaseBusiness, Laptop, Plus, Trash2, RefreshCw, TrendingUp, TrendingDown, Wallet, Landmark, CheckCircle2 } from 'lucide-svelte';

  const API = import.meta.env.PROD ? '' : (import.meta.env.VITE_API_URL || '');
  const categories = ['property','vehicle','investment','equipment','other'];
  let assets = [];
  let summary = { cashPosition:0, assets:0, liabilities:0, netWorth:0, assetCount:0, debtCount:0 };
  let loading = true;
  let saving = false;
  let error = '';
  let notice = '';
  let form = { name:'', category:'property', value:'', valuationDate:today() };
  let valuation = {};

  function today() {
    const d=new Date();
    return [d.getFullYear(),String(d.getMonth()+1).padStart(2,'0'),String(d.getDate()).padStart(2,'0')].join('-');
  }
  onMount(load);
  async function load() {
    loading=true; error='';
    try {
      const [a,n]=await Promise.all([
        fetch(API+'/api/assets',{credentials:'include'}),
        fetch(API+'/api/net-worth',{credentials:'include'})
      ]);
      const [assetBody,netBody]=await Promise.all([a.json(),n.json()]);
      if(!a.ok || !n.ok) throw new Error(assetBody.error || netBody.error || 'Could not load net worth.');
      assets=assetBody; summary=netBody;
    } catch(e) { error=e.message || 'Could not connect to the API.'; }
    finally { loading=false; }
  }
  async function addAsset() {
    saving=true; error=''; notice='';
    try {
      const response=await fetch(API+'/api/assets',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({...form,value:Number(form.value)})});
      const body=await response.json();
      if(!response.ok) throw new Error(body.error || 'Could not add asset.');
      assets=[body,...assets]; form={name:'',category:'property',value:'',valuationDate:today()};
      notice='Asset added to your net worth.'; await load();
    } catch(e) { error=e.message; }
    finally { saving=false; }
  }
  async function updateValue(asset) {
    const value=Number(valuation[asset.id]);
    if(!Number.isFinite(value) || value<0) return;
    saving=true; error=''; notice='';
    try {
      const response=await fetch(API+'/api/assets/'+asset.id+'/valuations',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({value,date:today()})});
      const body=await response.json();
      if(!response.ok) throw new Error(body.error || 'Could not update valuation.');
      assets=assets.map(item=>item.id===body.id?body:item); valuation[asset.id]='';
      notice='Asset valuation updated.'; await load();
    } catch(e) { error=e.message; }
    finally { saving=false; }
  }
  async function removeAsset(asset) {
    if(!confirm('Remove this asset and its valuation history?')) return;
    try {
      const response=await fetch(API+'/api/assets/'+asset.id,{method:'DELETE',credentials:'include'});
      if(!response.ok) throw new Error('Could not remove asset.');
      assets=assets.filter(item=>item.id!==asset.id); await load();
    } catch(e) { error=e.message; }
  }
  function money(value) {
    return new Intl.NumberFormat('en-KE',{style:'currency',currency:'KES',maximumFractionDigits:0}).format(value||0);
  }
  function categoryLabel(value) { return value.charAt(0).toUpperCase()+value.slice(1); }
  function assetIcon(category) {
    if(category==='property') return Building2;
    if(category==='vehicle') return CarFront;
    if(category==='investment') return BriefcaseBusiness;
    return Laptop;
  }
</script>

<svelte:head><title>Net worth — Ledger</title></svelte:head>

<div class="page-heading">
  <div><div class="eyebrow">SEE THE BIGGER PICTURE</div><h1>Net worth</h1><p>Track the value of what you own against what you owe.</p></div>
  <button class="button secondary" on:click={load} disabled={loading}><RefreshCw size={15}/> Refresh</button>
</div>

{#if error}<div class="networth-alert" role="alert">{error}<button on:click={load}>Retry</button></div>{/if}
{#if notice}<p class="networth-notice" role="status"><CheckCircle2 size={15}/>{notice}</p>{/if}

{#if loading}
  <div class="networth-loading"><RefreshCw size={18}/> Calculating your net worth…</div>
{:else}
  <section class="networth-hero">
    <div><span>Estimated net worth</span><strong>{money(summary.netWorth)}</strong><small>Assets + recorded cash position − outstanding debt</small></div>
    <div class="networth-hero-icon"><Landmark size={26}/></div>
  </section>

  <div class="networth-breakdown">
    <article><span class="breakdown-icon cash-icon"><Wallet size={17}/></span><small>Recorded cash position</small><strong>{money(summary.cashPosition)}</strong></article>
    <article><span class="breakdown-icon asset-icon"><TrendingUp size={17}/></span><small>Assets</small><strong>{money(summary.assets)}</strong></article>
    <article><span class="breakdown-icon liability-icon"><TrendingDown size={17}/></span><small>Outstanding debts</small><strong>{money(summary.liabilities)}</strong></article>
  </div>

  <div class="networth-layout">
    <section class="panel asset-form-panel">
      <div class="asset-panel-heading"><div><h2>Add an asset</h2><p>Record property, vehicles, investments or equipment.</p></div><Plus size={19}/></div>
      <form on:submit|preventDefault={addAsset}>
        <label class="field"><span>Asset name</span><input bind:value={form.name} required maxlength="120" placeholder="e.g. Toyota Fielder"/></label>
        <label class="field"><span>Asset category</span><select bind:value={form.category}>{#each categories as category}<option value={category}>{categoryLabel(category)}</option>{/each}</select></label>
        <label class="field"><span>Estimated value (KES)</span><input type="number" min="0" step="0.01" bind:value={form.value} required placeholder="e.g. 850000"/></label>
        <label class="field"><span>Valuation date</span><input type="date" bind:value={form.valuationDate} required/></label>
        <button class="button primary asset-submit" type="submit" disabled={saving}><Plus size={15}/> Add asset</button>
      </form>
    </section>

    <section class="panel asset-list-panel">
      <div class="asset-panel-heading"><div><h2>Your assets</h2><p>{summary.assetCount} tracked assets · latest recorded values</p></div><span class="asset-count">{assets.length}</span></div>
      {#if assets.length===0}
        <div class="asset-empty">No assets recorded yet. Add your first asset to start building your net worth.</div>
      {:else}
        {#each assets as asset}
          <article class="asset-item">
            <div class="asset-item-top">
              <span class="asset-item-icon"><svelte:component this={assetIcon(asset.category)} size={17}/></span>
              <div class="asset-item-name"><strong>{asset.name}</strong><small>{categoryLabel(asset.category)} · Valued {asset.valuationDate || 'not yet valued'}</small></div>
              <strong class="asset-value">{money(asset.currentValue)}</strong>
              <button class="asset-delete" aria-label={'Delete '+asset.name} on:click={()=>removeAsset(asset)}><Trash2 size={15}/></button>
            </div>
            <form class="valuation-form" on:submit|preventDefault={()=>updateValue(asset)}>
              <input type="number" min="0" step="0.01" bind:value={valuation[asset.id]} placeholder="Update value (KES)" aria-label={'New value for '+asset.name}/>
              <button class="button secondary small" type="submit" disabled={saving}>Update value</button>
            </form>
          </article>
        {/each}
      {/if}
    </section>
  </div>
{/if}

<p class="networth-disclaimer">The recorded cash position is calculated from income and expenses entered in Ledger; it is not a live bank balance. Add non-cash assets only to avoid counting cash twice. Asset values are estimates you enter, not market valuations.</p>

<style>
  .networth-hero{display:flex;align-items:center;justify-content:space-between;gap:20px;padding:25px 28px;margin:22px 0 15px;border-radius:16px;background:linear-gradient(115deg,#173c2d,#275a43);color:white}
  .networth-hero>div:first-child{display:grid;gap:8px}.networth-hero span{font-size:11px;color:#c5d8cc}.networth-hero strong{font-size:30px;letter-spacing:-.8px}.networth-hero small{font-size:10px;color:#c5d8cc}.networth-hero-icon{display:grid;place-items:center;width:52px;height:52px;border:1px solid #ffffff30;border-radius:15px;color:#d7e7dc}
  .networth-breakdown{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:13px;margin-bottom:16px}.networth-breakdown article{display:grid;grid-template-columns:34px 1fr;column-gap:10px;align-items:center;padding:16px;background:white;border:1px solid #e8edf2;border-radius:13px}
  .breakdown-icon{grid-row:span 2;display:grid;place-items:center;width:34px;height:34px;border-radius:10px}.cash-icon{background:#edf2f8;color:#6785a6}.asset-icon{background:#eaf3ed;color:#52886b}.liability-icon{background:#f8eee8;color:#bd876b}
  .networth-breakdown small{font-size:10px;color:#8993a0}.networth-breakdown strong{font-size:17px;color:#344153;margin-top:3px}
  .networth-layout{display:grid;grid-template-columns:minmax(260px,.75fr) minmax(0,1.25fr);gap:15px}.asset-form-panel,.asset-list-panel{padding:21px}
  .asset-panel-heading{display:flex;align-items:flex-start;justify-content:space-between;gap:12px;margin-bottom:19px}.asset-panel-heading>svg{color:#67957b}.asset-panel-heading h2{font-size:15px;color:#344153;margin:0 0 5px}.asset-panel-heading p{font-size:11px;color:#8993a0;margin:0}
  .asset-form-panel .field{display:grid;gap:6px;margin-bottom:13px}.asset-form-panel .field span{font-size:11px;color:#667386;font-weight:650}.asset-form-panel input,.asset-form-panel select{width:100%;box-sizing:border-box;min-height:39px;padding:9px 11px;border:1px solid #e3e9e5;border-radius:9px;background:white;color:#263447;font:inherit;font-size:12px}
  .asset-submit{width:100%;display:flex;align-items:center;justify-content:center;gap:7px}
  .asset-count{display:grid;place-items:center;min-width:25px;height:25px;padding:0 7px;border-radius:8px;background:#edf4ef;color:#56856d;font-size:11px;font-weight:700}
  .asset-item{padding:15px 0;border-bottom:1px solid #eff2f4}.asset-item:last-child{border-bottom:0;padding-bottom:0}.asset-item-top{display:flex;align-items:center;gap:10px}
  .asset-item-icon{display:grid;place-items:center;flex:0 0 34px;width:34px;height:34px;border-radius:10px;background:#edf4ef;color:#58866e}.asset-item-name{display:grid;gap:4px;flex:1;min-width:0}.asset-item-name strong{font-size:12px;color:#344153}.asset-item-name small{font-size:10px;color:#8993a0}.asset-value{font-size:12px;color:#4f8668;white-space:nowrap}
  .asset-delete{border:0;background:transparent;color:#9aa3ad;padding:5px;cursor:pointer}.asset-delete:hover{color:#b65d4d}
  .valuation-form{display:flex;gap:8px;margin:11px 0 0 44px}.valuation-form input{flex:1;min-width:0;height:33px;border:1px solid #e5e9ed;border-radius:8px;padding:0 9px;font-size:11px}
  .asset-empty,.networth-loading{display:flex;align-items:center;justify-content:center;gap:8px;min-height:100px;color:#8993a0;text-align:center;font-size:12px;line-height:1.6}.networth-disclaimer{font-size:10px;color:#8993a0;line-height:1.6;margin:15px 2px}
  .networth-alert{display:flex;justify-content:space-between;align-items:center;padding:12px 14px;border-radius:10px;background:#fff3f0;color:#a34d3f;font-size:12px}.networth-alert button{border:0;background:transparent;color:inherit;text-decoration:underline;cursor:pointer}.networth-notice{display:flex;align-items:center;gap:7px;color:#4e8b70;font-size:12px}
  @media(max-width:850px){.networth-layout{grid-template-columns:1fr}}
  @media(max-width:650px){.networth-breakdown{grid-template-columns:1fr}.networth-hero{padding:21px}.networth-hero strong{font-size:25px}.asset-form-panel,.asset-list-panel{padding:17px}.valuation-form{margin-left:0}.asset-value{font-size:11px}}
</style>
