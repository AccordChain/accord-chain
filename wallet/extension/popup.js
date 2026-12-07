// Accord Wallet popup logic.
// Keys live only in chrome.storage.local. Only *signed* transactions are
// ever sent, and only to the node URL the user entered.
// Signing matches accord-mainnet Go code exactly (see ed25519.js:
// canonical payload, SHA-256 hash, Ed25519 signature, fee 0).
(function () {
  'use strict';

  var UNIT = 1000000n; // 1 ACRD = 1,000,000 base units (6 decimals)
  var DEFAULT_NODE = 'http://127.0.0.1:8001';
  var store = chrome.storage.local;

  var $ = function (id) { return document.getElementById(id); };
  var state = { wallet: null, nodeUrl: DEFAULT_NODE, demo: false, busy: false };

  // ---------- storage ----------
  function storeGet(keys) { return store.get(keys); }
  function storeSet(obj) { return store.set(obj); }
  function storeRemove(keys) { return store.remove(keys); }

  // ---------- helpers ----------
  function setStatus(msg, kind) {
    var el = $('status');
    el.textContent = msg || '';
    el.className = 'status' + (kind ? ' ' + kind : '');
  }
  function isValidAddress(a) { return /^accord1[0-9a-f]{40}$/.test(a || ''); }
  function parseAmount(str) {
    // Decimal ACRD string -> base units (BigInt). Throws on bad input.
    var s = String(str || '').trim();
    if (!/^\d+(\.\d{1,6})?$/.test(s)) throw new Error('amount must be a number with at most 6 decimals');
    var parts = s.split('.');
    var whole = BigInt(parts[0]) * UNIT;
    var frac = 0n;
    if (parts[1]) frac = BigInt((parts[1] + '000000').slice(0, 6));
    var total = whole + frac;
    if (total <= 0n) throw new Error('amount must be greater than 0');
    return total;
  }
  function fmtAcrd(base) {
    // base units (number/BigInt) -> "1,234.500000 ACRD"
    var b = BigInt(base);
    var whole = b / UNIT, frac = b % UNIT;
    return whole.toLocaleString('en-US') + '.' + frac.toString().padStart(6, '0') + ' ACRD';
  }
  function copyText(text, label) {
    function done() { setStatus((label || 'Copied') + ' ✓', 'ok'); }
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(done, function () { fallbackCopy(text); done(); });
    } else { fallbackCopy(text); done(); }
  }
  function fallbackCopy(text) {
    var ta = document.createElement('textarea');
    ta.value = text; document.body.appendChild(ta); ta.select();
    try { document.execCommand('copy'); } catch (e) { /* ignore */ }
    document.body.removeChild(ta);
  }
  function shortHash(h) { return h ? h.slice(0, 12) + '…' + h.slice(-6) : ''; }

  // ---------- node API ----------
  async function nodeFetch(path, opts) {
    var url = state.nodeUrl.replace(/\/+$/, '') + path;
    var ctrl = new AbortController();
    var timer = setTimeout(function () { ctrl.abort(); }, 8000);
    try {
      var res = await fetch(url, Object.assign({ signal: ctrl.signal }, opts || {}));
      return res;
    } finally { clearTimeout(timer); }
  }
  async function checkNode() {
    var dot = $('nodeDot');
    try {
      var res = await nodeFetch('/status');
      if (!res.ok) throw new Error('HTTP ' + res.status);
      var st = await res.json();
      dot.className = 'dot on';
      $('nodeStatus').textContent = 'Connected: ' + (st.chain_id || '?') +
        ' · height ' + (st.height != null ? st.height : '?') +
        ' · ' + (st.validators != null ? st.validators : '?') + ' validator(s)';
      return st;
    } catch (e) {
      dot.className = 'dot off';
      $('nodeStatus').textContent = 'Node unreachable at ' + state.nodeUrl +
        ' — start a node, fix the URL, or enable Demo mode.';
      return null;
    }
  }
  async function getAccount(addr) {
    var res = await nodeFetch('/account/' + addr);
    if (!res.ok) throw new Error('account lookup failed (HTTP ' + res.status + ')');
    return res.json();
  }
  async function postTx(tx) {
    var res = await nodeFetch('/tx', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(tx)
    });
    if (!res.ok) {
      var t = '';
      try { t = await res.text(); } catch (e) { /* ignore */ }
      throw new Error('node rejected tx (HTTP ' + res.status + '): ' + t);
    }
    return res.json();
  }
  async function waitConfirm(hash) {
    for (var i = 0; i < 120; i++) { // up to ~60s (node makes blocks ~1s when busy)
      await new Promise(function (r) { setTimeout(r, 500); });
      try {
        var res = await nodeFetch('/tx/' + hash);
        if (res.ok) {
          var d = await res.json();
          if (d.confirmed) return d.block;
        }
      } catch (e) { /* keep polling */ }
    }
    throw new Error('tx accepted but not confirmed within 60s — check the node');
  }

  // ---------- demo mode (clearly labelled simulation) ----------
  async function demoState() {
    var d = await storeGet('accord_demo_state');
    var s = d.accord_demo_state || { balanceBase: 100000 * 1000000, nonce: 0, block: 128540, invoices: {} };
    return s;
  }
  async function saveDemoState(s) { await storeSet({ accord_demo_state: s }); }
  async function demoSend(tx) {
    var s = await demoState();
    await new Promise(function (r) { setTimeout(r, 900); });
    s.nonce = tx.nonce + 1;
    s.block += 1;
    if (tx.type === 'payment') s.balanceBase -= Number(tx.amount);
    if (tx.type === 'create_invoice' && tx.invoice_id) {
      s.invoices[tx.invoice_id] = { payer: tx.to, amount: Number(tx.amount), status: 'created' };
    }
    if (tx.type === 'pay_invoice' && tx.invoice_id && s.invoices[tx.invoice_id]) {
      s.invoices[tx.invoice_id].status = 'paid';
      s.balanceBase -= Number(tx.amount);
    }
    if (tx.type === 'reconcile') {
      if (tx.invoice_id && s.invoices[tx.invoice_id]) s.invoices[tx.invoice_id].status = 'reconciled';
      else Object.keys(s.invoices).forEach(function (k) { if (s.invoices[k].status === 'paid') s.invoices[k].status = 'reconciled'; });
    }
    await saveDemoState(s);
    return { block: s.block, demo: true };
  }

  // ---------- wallet ----------
  function renderWallet() {
    var has = !!state.wallet;
    $('noWallet').classList.toggle('hidden', has);
    $('wallet').classList.toggle('hidden', !has);
    if (has) {
      $('address').value = state.wallet.address;
      $('pubkey').value = state.wallet.publicKeyHex;
    }
  }
  async function saveWallet(w) {
    state.wallet = w;
    await storeSet({ accord_wallet: w });
    renderWallet();
  }
  async function loadWallet() {
    var d = await storeGet(['accord_wallet', 'accord_node_url', 'accord_demo']);
    state.wallet = d.accord_wallet || null;
    state.nodeUrl = d.accord_node_url || DEFAULT_NODE;
    state.demo = !!d.accord_demo;
    $('nodeUrl').value = state.nodeUrl;
    $('demoToggle').checked = state.demo;
    applyDemoUI();
    renderWallet();
  }
  function applyDemoUI() {
    $('banner').classList.toggle('hidden', !state.demo);
    $('nodeDot').className = 'dot ' + (state.demo ? 'demo' : 'off');
    if (state.demo) $('nodeStatus').textContent = 'Demo mode: simulated chain in this browser. No node needed, no real ACRD.';
  }

  async function refreshBalance() {
    if (!state.wallet) return;
    try {
      if (state.demo) {
        var s = await demoState();
        $('balance').textContent = fmtAcrd(s.balanceBase) + ' (demo)';
        $('nonceLine').textContent = 'Nonce ' + s.nonce + ' · simulated block #' + s.block;
        return;
      }
      var acc = await getAccount(state.wallet.address);
      $('balance').textContent = fmtAcrd(acc.balance_base_units || 0);
      $('nonceLine').textContent = 'Nonce ' + (acc.nonce || 0);
    } catch (e) {
      $('balance').textContent = '—';
      $('nonceLine').textContent = 'Could not reach node: ' + e.message;
    }
  }

  // ---------- activity ----------
  async function logActivity(entry) {
    var d = await storeGet('accord_activity');
    var list = d.accord_activity || [];
    list.unshift(entry);
    await storeSet({ accord_activity: list.slice(0, 50) });
    renderActivity(list);
  }
  function renderActivity(list) {
    var el = $('activityList');
    if (!list || !list.length) { el.innerHTML = '<span class="muted">No transactions yet.</span>'; return; }
    el.innerHTML = '';
    list.forEach(function (a) {
      var div = document.createElement('div');
      div.className = 'act';
      var cls = a.status === 'confirmed' ? 'ok' : (a.status === 'failed' ? 'bad' : 'pend');
      div.innerHTML = '';
      var t = document.createElement('div');
      t.innerHTML = '<b></b> <span class="' + cls + '"></span>';
      t.querySelector('b').textContent = a.type;
      t.querySelector('span').textContent = a.status + (a.block != null ? ' · block ' + a.block : '') + (a.demo ? ' · demo' : '');
      var h = document.createElement('div');
      h.className = 'hash';
      h.textContent = a.hash || '';
      var m = document.createElement('div');
      m.className = 'muted small';
      m.textContent = a.detail || '';
      div.appendChild(t); div.appendChild(h); div.appendChild(m);
      el.appendChild(div);
    });
  }
  async function loadActivity() {
    var d = await storeGet('accord_activity');
    renderActivity(d.accord_activity || []);
  }

  // ---------- send a signed tx ----------
  async function sendSignedTx(fields, label) {
    if (!state.wallet) { setStatus('Create or import a wallet first.', 'err'); return; }
    if (state.busy) return;
    state.busy = true;
    setStatus('Signing ' + label + '…', 'busy');
    try {
      var nonce, block;
      var base = {
        type: fields.type, from: state.wallet.address,
        fee: 0, public_key: state.wallet.publicKeyHex
      };
      if (fields.to) base.to = fields.to;
      if (fields.amount) base.amount = Number(fields.amount);
      if (fields.invoice_id) base.invoice_id = fields.invoice_id;
      if (fields.memo) base.memo = fields.memo;
      if (fields.recipients) base.recipients = fields.recipients;
      // v1.2: bind the signature to the node's chain. Demo mode simulates
      // accord-mainnet-1; live mode reads the chain_id from /status.
      var chainId = 'accord-mainnet-1';
      if (!state.demo) {
        var st = await checkNode();
        if (st && st.chain_id) chainId = st.chain_id;
      }
      base.chain_id = chainId;

      var signed;
      if (state.demo) {
        var s = await demoState();
        nonce = s.nonce;
        base.nonce = nonce;
        signed = await AccordEd.signTx(state.wallet.seedHex, base);
        var dr = await demoSend(signed);
        block = dr.block;
      } else {
        var acc = await getAccount(state.wallet.address);
        nonce = acc.nonce || 0;
        base.nonce = nonce;
        signed = await AccordEd.signTx(state.wallet.seedHex, base);
        setStatus('Signed. Sending to node…', 'busy');
        await postTx(signed);
        setStatus('Accepted by node, waiting for confirmation…', 'busy');
        block = await waitConfirm(signed.hash);
      }
      await logActivity({
        type: fields.type, hash: signed.hash, status: 'confirmed', block: block,
        demo: state.demo, detail: label, time: Date.now()
      });
      setStatus('✓ ' + label + ' confirmed in block ' + block +
        ' — tx ' + shortHash(signed.hash) + (state.demo ? ' (demo)' : ''), 'ok');
      await refreshBalance();
      return signed;
    } catch (e) {
      setStatus('✗ ' + e.message, 'err');
      try {
        await logActivity({ type: fields.type, hash: '', status: 'failed', block: null, demo: state.demo, detail: label + ': ' + e.message, time: Date.now() });
      } catch (e2) { /* ignore */ }
      return null;
    } finally {
      state.busy = false;
    }
  }

  // ---------- wire up UI ----------
  function switchTab(name) {
    document.querySelectorAll('.tab').forEach(function (t) {
      t.classList.toggle('active', t.dataset.tab === name);
    });
    ['send', 'invoice', 'activity'].forEach(function (n) {
      $('tab-' + n).classList.toggle('hidden', n !== name);
    });
    if (name === 'activity') loadActivity();
  }

  document.addEventListener('DOMContentLoaded', async function () {
    document.querySelectorAll('.tab').forEach(function (t) {
      t.addEventListener('click', function () { switchTab(t.dataset.tab); });
    });

    await loadWallet();
    await loadActivity();
    if (state.demo) { await refreshBalance(); } else { await checkNode(); await refreshBalance(); }

    $('saveNode').addEventListener('click', async function () {
      var v = $('nodeUrl').value.trim().replace(/\/+$/, '');
      if (!/^https?:\/\/.+/.test(v)) { setStatus('Node URL must start with http:// or https://', 'err'); return; }
      state.nodeUrl = v;
      await storeSet({ accord_node_url: v });
      setStatus('Node URL saved.', 'ok');
      if (!state.demo) { await checkNode(); await refreshBalance(); }
    });

    $('demoToggle').addEventListener('change', async function () {
      state.demo = $('demoToggle').checked;
      await storeSet({ accord_demo: state.demo });
      applyDemoUI();
      if (state.demo) { setStatus('Demo mode on — simulated balance, no node needed.', 'ok'); await refreshBalance(); }
      else { setStatus('Demo mode off.', ''); await checkNode(); await refreshBalance(); }
    });

    $('createWallet').addEventListener('click', async function () {
      try {
        var kp = await AccordEd.generateKeypair();
        await saveWallet({ seedHex: kp.seedHex, publicKeyHex: kp.publicKeyHex, address: kp.address });
        setStatus('✓ Wallet created: ' + kp.address + ' — download your key file NOW and keep it safe.', 'ok');
        await refreshBalance();
      } catch (e) { setStatus('✗ ' + e.message, 'err'); }
    });

    $('importWallet').addEventListener('click', async function () {
      var raw = $('importInput').value.trim();
      if (!raw) { setStatus('Paste a seed hex or key-file JSON first.', 'err'); return; }
      try {
        var seedHex = null, pubHex = null, addr = null;
        if (raw.startsWith('{')) {
          var kf = JSON.parse(raw);
          seedHex = (kf.private_key_hex || '').trim();
          pubHex = (kf.public_key_hex || '').trim();
          addr = (kf.address || '').trim();
        } else {
          seedHex = raw.replace(/^0x/, '');
        }
        if (!/^[0-9a-fA-F]{64}$/.test(seedHex)) throw new Error('seed must be 64 hex characters (32 bytes)');
        var kp = await AccordEd.keypairFromSeed(AccordEd.hexToBytes(seedHex.toLowerCase()));
        if (addr && addr !== kp.address) throw new Error('key file address does not match the seed');
        if (pubHex && pubHex.toLowerCase() !== kp.publicKeyHex) throw new Error('key file public key does not match the seed');
        await saveWallet({ seedHex: kp.seedHex, publicKeyHex: kp.publicKeyHex, address: kp.address });
        $('importInput').value = '';
        setStatus('✓ Wallet imported: ' + kp.address, 'ok');
        await refreshBalance();
      } catch (e) { setStatus('✗ Import failed: ' + e.message, 'err'); }
    });

    $('copyAddress').addEventListener('click', function () { if (state.wallet) copyText(state.wallet.address, 'Address copied'); });
    $('copyPubkey').addEventListener('click', function () { if (state.wallet) copyText(state.wallet.publicKeyHex, 'Public key copied'); });
    $('refresh').addEventListener('click', async function () { if (!state.demo) await checkNode(); await refreshBalance(); });

    $('downloadKey').addEventListener('click', function () {
      if (!state.wallet) return;
      var kf = {
        private_key_hex: state.wallet.seedHex,
        public_key_hex: state.wallet.publicKeyHex,
        address: state.wallet.address
      };
      var blob = new Blob([JSON.stringify(kf, null, 2)], { type: 'application/json' });
      var a = document.createElement('a');
      a.href = URL.createObjectURL(blob);
      a.download = 'accord-wallet-key.json';
      document.body.appendChild(a); a.click(); document.body.removeChild(a);
      setTimeout(function () { URL.revokeObjectURL(a.href); }, 1000);
      setStatus('Key file downloaded — store it somewhere safe, never share it.', 'ok');
    });

    $('forgetWallet').addEventListener('click', async function () {
      if (!confirm('Forget this wallet in the extension? Make sure you saved your key file first — without it the funds are gone forever.')) return;
      state.wallet = null;
      await storeRemove('accord_wallet');
      renderWallet();
      $('balance').textContent = '—';
      setStatus('Wallet forgotten in this browser. Your key file (if saved) still works.', '');
    });

    $('sendBtn').addEventListener('click', async function () {
      try {
        var to = $('toAddr').value.trim();
        if (!isValidAddress(to)) { setStatus('Enter a valid accord1 address (accord1 + 40 hex chars).', 'err'); return; }
        var amount = parseAmount($('amount').value);
        await sendSignedTx({
          type: 'payment', to: to, amount: amount, memo: $('memo').value.trim() || undefined
        }, 'Sent ' + fmtAcrd(amount) + ' to ' + to.slice(0, 14) + '…');
      } catch (e) { setStatus('✗ ' + e.message, 'err'); }
    });

    $('createInvBtn').addEventListener('click', async function () {
      try {
        var payer = $('invPayer').value.trim();
        if (!isValidAddress(payer)) { setStatus('Enter a valid payer accord1 address.', 'err'); return; }
        var amount = parseAmount($('invAmount').value);
        var id = $('invId').value.trim();
        if (!id) { setStatus('Enter an invoice ID.', 'err'); return; }
        await sendSignedTx({
          type: 'create_invoice', to: payer, amount: amount,
          invoice_id: id, memo: $('invDesc').value.trim() || undefined
        }, 'Invoice ' + id + ' created for ' + fmtAcrd(amount));
      } catch (e) { setStatus('✗ ' + e.message, 'err'); }
    });

    $('payInvBtn').addEventListener('click', async function () {
      try {
        var id = $('payInvId').value.trim();
        if (!id) { setStatus('Enter an invoice ID.', 'err'); return; }
        var amount = parseAmount($('payInvAmount').value);
        await sendSignedTx({
          type: 'pay_invoice', amount: amount, invoice_id: id
        }, 'Invoice ' + id + ' paid (' + fmtAcrd(amount) + ')');
      } catch (e) { setStatus('✗ ' + e.message, 'err'); }
    });

    $('recBtn').addEventListener('click', async function () {
      var id = $('recInvId').value.trim();
      await sendSignedTx({
        type: 'reconcile', invoice_id: id || undefined
      }, id ? ('Invoice ' + id + ' reconciled') : 'All paid invoices reconciled');
    });

    $('payrollBtn').addEventListener('click', async function () {
      try {
        var id = $('payrollId').value.trim();
        if (!id) { setStatus('Enter a payroll batch ID.', 'err'); return; }
        var lines = $('payrollList').value.split('\n').map(function (l) { return l.trim(); }).filter(Boolean);
        if (!lines.length) { setStatus('Add at least one recipient (address:amount).', 'err'); return; }
        var recips = lines.map(function (l) {
          var parts = l.split(':');
          if (parts.length !== 2 || !isValidAddress(parts[0].trim())) throw new Error('bad payroll line: ' + l);
          return { address: parts[0].trim(), amount: Number(parseAmount(parts[1])) };
        });
        await sendSignedTx({
          type: 'payroll_batch', invoice_id: id, recipients: recips
        }, 'Payroll batch ' + id + ' sent to ' + recips.length + ' recipient(s)');
      } catch (e) { setStatus('✗ ' + e.message, 'err'); }
    });

    $('clearActivity').addEventListener('click', async function () {
      await storeRemove('accord_activity');
      renderActivity([]);
    });
  });
})();
