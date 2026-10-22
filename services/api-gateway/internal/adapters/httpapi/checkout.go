package httpapi

import "net/http"

// checkoutPage is the public payment-link page served at /pay/{token}.
// It is embedded in the gateway so the checkout works even when the
// channel frontends are not deployed. The page is intentionally
// dependency-free: it calls GET /api/v1/pay/{token} for the preview and
// POST /api/v1/pay/{token} to pay — the link token is the credential.
const checkoutPage = `<!doctype html>
<html lang="pt-BR">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Checkout</title>
<style>
:root{--ink:#0b0e14;--ink2:#12151d;--ink3:#1b2030;--line:#232a3b;--fg:#e8ecf4;--fg2:#97a0b4;--fg3:#6b7488;--acc:#f0a840;--ok:#3dd68c;--bad:#ef4444}
*{box-sizing:border-box;margin:0}
body{background:var(--ink);color:var(--fg);font:15px/1.5 Inter,system-ui,sans-serif;min-height:100vh;display:grid;place-items:center;padding:24px}
.card{background:var(--ink2);border:1px solid var(--line);border-radius:16px;width:100%;max-width:420px;padding:32px}
.brand{display:flex;align-items:center;gap:10px;margin-bottom:24px}
.logo{width:34px;height:34px;border-radius:9px;background:var(--acc);display:grid;place-items:center;font:700 15px ui-monospace,monospace;color:#0b0e14}
.brand small{display:block;color:var(--fg3);font-size:11px}
h1{font-size:19px;font-weight:600;letter-spacing:-.02em}
.amount{font:600 34px/1.1 ui-monospace,monospace;margin:20px 0 4px}
.desc{color:var(--fg2);font-size:13px}
.meta{margin-top:14px;padding-top:14px;border-top:1px solid var(--line);color:var(--fg3);font:11px ui-monospace,monospace}
select,input{width:100%;background:var(--ink3);border:1px solid var(--line);border-radius:9px;color:var(--fg);padding:11px 12px;font-size:14px;margin-top:6px}
label{display:block;margin-top:16px;font-size:12px;color:var(--fg2)}
button{width:100%;margin-top:22px;background:var(--acc);border:0;border-radius:9px;color:#0b0e14;font:600 15px Inter,sans-serif;padding:13px;cursor:pointer}
button:disabled{opacity:.5;cursor:default}
.note{text-align:center;color:var(--fg3);font-size:11px;margin-top:16px}
.state{text-align:center;padding:28px 0}
.state .big{font-size:40px;margin-bottom:12px}
.err{color:var(--bad);font-size:13px;margin-top:14px}
.ok .big{color:var(--ok)}
.hidden{display:none}
</style>
</head>
<body>
<div class="card">
  <div class="brand"><span class="logo">VY</span><div><b>TechBan</b><small>checkout seguro · sandbox</small></div></div>
  <div id="loading" class="state">Carregando…</div>
  <div id="form" class="hidden">
    <h1>Pagamento</h1>
    <div class="amount" id="amount"></div>
    <p class="desc" id="desc"></p>
    <p class="meta" id="meta"></p>
    <form id="payform">
      <label for="method">Forma de pagamento
        <select id="method"><option value="pix">Pix</option><option value="boleto">Boleto</option><option value="card">Cartão</option></select>
      </label>
      <button id="paybtn" type="submit">Pagar agora</button>
    </form>
    <p class="note">Link de pagamento · o token é a credencial — nunca compartilhe com terceiros.</p>
  </div>
  <div id="done" class="state ok hidden"><div class="big">✓</div><h1>Pagamento registrado</h1><p class="desc" id="doneDetail"></p><p class="meta" id="doneMeta"></p></div>
  <div id="fail" class="state hidden"><div class="big">✕</div><h1>Não foi possível pagar</h1><p class="desc" id="failDetail"></p></div>
</div>
<script>
const token = location.pathname.split('/').filter(Boolean).pop();
const fmt = c => (c/100).toLocaleString('pt-BR',{style:'currency',currency:'BRL'});
const $ = id => document.getElementById(id);
const show = id => {['loading','form','done','fail'].forEach(x=>$(x).classList.toggle('hidden',x!==id))};
const esc = s => String(s).replace(/[<>&"]/g,c=>({'<':'&lt;','>':'&gt;','&':'&amp;','"':'&quot;'}[c]));
(async () => {
  try {
    const r = await fetch('/api/v1/pay/'+token);
    if (!r.ok) throw new Error(r.status===404?'Link inválido ou expirado.':'Falha ao carregar o link.');
    const {link:l} = await r.json();
    if (!l.active) throw new Error('Este link foi revogado.');
    if (l.maxUses && l.uses>=l.maxUses) throw new Error('Este link já esgotou o número de usos.');
    $('amount').textContent = fmt(l.amountCents);
    $('desc').textContent = l.description||'';
    const bits=[l.kind==='recurring'?'link recorrente':'pagamento único'];
    if(l.maxUses) bits.push('usos: '+l.uses+'/'+l.maxUses);
    if(l.expiresAt) bits.push('expira '+new Date(l.expiresAt).toLocaleDateString('pt-BR'));
    $('meta').textContent=bits.join(' · ');
    show('form');
  } catch(e){ $('failDetail').textContent=e.message; show('fail'); }
})();
$('payform').addEventListener('submit', async ev => {
  ev.preventDefault(); $('paybtn').disabled=true;
  try {
    const r = await fetch('/api/v1/pay/'+token,{method:'POST',headers:{'Content-Type':'application/json'},
      body:JSON.stringify({method:$('method').value,externalId:'checkout-'+Date.now(),idempotencyKey:crypto.randomUUID()})});
    const d = await r.json();
    if (!r.ok) throw new Error(d.error||'Pagamento recusado ('+r.status+').');
    $('doneDetail').textContent = fmt(d.payment.amountCents)+' via '+d.payment.method+' — status '+d.payment.status;
    $('doneMeta').textContent = 'id '+d.payment.id;
    show('done');
  } catch(e){ $('failDetail').textContent=e.message; show('fail'); $('paybtn').disabled=false; }
});
</script>
</body>
</html>`

// Checkout serves the public payment-link page at /pay/{token}. Public
// by design — the link token is the credential (same trust model as
// the POST it performs).
func Checkout(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(checkoutPage))
}
