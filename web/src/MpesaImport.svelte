<script>
  import { FileSpreadsheet, Upload, CheckCircle2, ShieldCheck, RefreshCw } from 'lucide-svelte';

  const API = import.meta.env.PROD ? '' : (import.meta.env.VITE_API_URL || '');
  let fileInput;
  let selectedFile = null;
  let uploading = false;
  let error = '';
  let result = null;
  let dragActive = false;

  function chooseFile(event) {
    selectedFile = event.currentTarget.files?.[0] || null;
    result = null; error = '';
  }

  function onDrop(event) {
    event.preventDefault(); dragActive = false;
    const file = event.dataTransfer?.files?.[0];
    if (file) {
      if (!file.name.toLowerCase().endsWith('.csv')) { error = 'Please choose a CSV statement.'; return; }
      selectedFile = file; result = null; error = '';
    }
  }

  async function importStatement() {
    if (!selectedFile) return;
    uploading = true; error = ''; result = null;
    try {
      const form = new FormData();
      form.append('file',selectedFile);
      const response = await fetch(API + '/api/import/mpesa',{method:'POST',credentials:'include',body:form});
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'Could not import this statement.');
      result = body; selectedFile = null;
      if (fileInput) fileInput.value = '';
    } catch (e) { error = e.message || 'Could not connect to the finance API.'; }
    finally { uploading = false; }
  }

  function reset() {
    selectedFile = null; result = null; error = '';
    if (fileInput) fileInput.value = '';
  }
</script>

<svelte:head><title>M-Pesa import — Ledger</title></svelte:head>

<div class="page-heading">
  <div><div class="eyebrow">KENYA-READY FINANCE</div><h1>Import M-Pesa statement</h1><p>Bring your M-Pesa activity into Ledger without entering every transaction manually.</p></div>
</div>

<div class="mpesa-layout">
  <section class="panel mpesa-panel">
    <div class="mpesa-panel-heading"><span class="mpesa-icon"><FileSpreadsheet size={20}/></span><div><h2>Upload your statement</h2><p>CSV format · Maximum 5 MB · Up to 5,000 rows</p></div></div>

    {#if result}
      <div class="import-success" role="status">
        <span><CheckCircle2 size={23}/></span>
        <h3>Statement imported</h3>
        <p>Your transactions have been added to your ledger.</p>
        <div class="import-counts">
          <div><strong>{result.imported}</strong><small>Imported</small></div>
          <div><strong>{result.duplicates}</strong><small>Duplicates</small></div>
          <div><strong>{result.skipped}</strong><small>Skipped</small></div>
        </div>
        <button class="button primary" on:click={reset}>Import another statement</button>
      </div>
    {:else}
      <div class="upload-dropzone" class:drag-active={dragActive} role="button" tabindex="0"
        on:dragover|preventDefault={() => dragActive = true}
        on:dragleave={() => dragActive = false}
        on:drop={onDrop}
        on:keydown={(event) => event.key === 'Enter' && fileInput?.click()}>
        <span class="upload-symbol"><Upload size={22}/></span>
        <strong>{selectedFile ? selectedFile.name : 'Choose your M-Pesa CSV file'}</strong>
        <small>{selectedFile ? (selectedFile.size / 1024).toFixed(1) + ' KB · Ready to import' : 'Drag and drop your statement here, or browse your computer.'}</small>
        <button type="button" class="button secondary browse-button" on:click={() => fileInput?.click()}>Browse files</button>
        <input bind:this={fileInput} type="file" accept=".csv,text/csv" on:change={chooseFile} hidden/>
      </div>
      {#if error}<p class="mpesa-error" role="alert">{error}</p>{/if}
      <div class="mpesa-actions">
        {#if selectedFile}<button class="button secondary" type="button" on:click={reset} disabled={uploading}>Remove file</button>{/if}
        <button class="button primary" type="button" on:click={importStatement} disabled={!selectedFile || uploading}>{#if uploading}<RefreshCw size={15}/> Importing…{:else}<Upload size={15}/> Import transactions{/if}</button>
      </div>
    {/if}
  </section>

  <aside class="panel mpesa-guide">
    <span class="guide-icon"><ShieldCheck size={19}/></span>
    <h2>What happens to your data?</h2>
    <ul>
      <li>Only completed transactions with a receipt reference are imported.</li>
      <li>Income and withdrawals are identified from the Paid In and Withdrawn columns.</li>
      <li>Receipt references prevent the same transaction from being imported twice.</li>
      <li>Transaction categories are suggested from the M-Pesa description and can be edited later.</li>
      <li>Your uploaded file is processed in memory and is not stored as a statement attachment.</li>
    </ul>
    <div class="format-note"><strong>Expected columns</strong><span>Receipt No. · Completion Time · Details · Transaction Status · Paid In · Withdrawn</span></div>
  </aside>
</div>

<style>
  .mpesa-layout{display:grid;grid-template-columns:minmax(0,1.25fr) minmax(260px,.75fr);gap:16px;margin-top:22px}
  .mpesa-panel,.mpesa-guide{padding:23px}
  .mpesa-panel-heading{display:flex;align-items:center;gap:12px;margin-bottom:21px}.mpesa-icon{display:grid;place-items:center;width:40px;height:40px;border-radius:11px;background:#eaf3ed;color:#4d896c}
  .mpesa-panel-heading h2,.mpesa-guide h2{font-size:15px;color:#344153;margin:0 0 5px}.mpesa-panel-heading p{font-size:11px;color:#8993a0;margin:0}
  .upload-dropzone{min-height:245px;border:1.5px dashed #cbd8ce;border-radius:14px;background:#fbfdfb;display:flex;flex-direction:column;align-items:center;justify-content:center;text-align:center;padding:20px;gap:10px;outline:none}
  .upload-dropzone.drag-active{border-color:#5d987b;background:#f0f7f1}.upload-symbol{display:grid;place-items:center;width:48px;height:48px;border-radius:14px;background:#eaf3ed;color:#4d896c}
  .upload-dropzone strong{font-size:13px;color:#344153;overflow-wrap:anywhere}.upload-dropzone small{max-width:330px;font-size:11px;color:#8993a0;line-height:1.5}
  .browse-button{margin-top:4px}.mpesa-actions{display:flex;justify-content:flex-end;gap:9px;margin-top:16px}.mpesa-actions .button{display:flex;align-items:center;gap:7px}
  .mpesa-error{padding:10px 12px;border-radius:9px;background:#fff3f0;color:#a34d3f;font-size:11px}
  .guide-icon{display:grid;place-items:center;width:36px;height:36px;border-radius:10px;background:#eaf3ed;color:#4d896c;margin-bottom:14px}
  .mpesa-guide ul{padding-left:18px;margin:15px 0;display:grid;gap:11px;color:#748091;font-size:11px;line-height:1.6}
  .format-note{display:grid;gap:7px;padding:13px;background:#f7faf7;border:1px solid #edf1ed;border-radius:10px}.format-note strong{font-size:10px;color:#536c5c}.format-note span{font-size:10px;line-height:1.5;color:#87928c}
  .import-success{min-height:245px;display:flex;flex-direction:column;align-items:center;justify-content:center;text-align:center}.import-success>span{color:#4e8b70}.import-success h3{font-size:16px;color:#344153;margin:12px 0 5px}.import-success p{font-size:11px;color:#8993a0;margin:0}
  .import-counts{display:grid;grid-template-columns:repeat(3,1fr);gap:12px;width:100%;margin:22px 0}.import-counts div{display:grid;gap:5px;padding:12px 5px;border-radius:10px;background:#f7faf7}.import-counts strong{font-size:20px;color:#344153}.import-counts small{font-size:10px;color:#8993a0}
  @media(max-width:800px){.mpesa-layout{grid-template-columns:1fr}}
  @media(max-width:540px){.mpesa-panel,.mpesa-guide{padding:17px}.mpesa-actions{flex-direction:column}.mpesa-actions .button{justify-content:center}}
</style>
