// ed25519.js — Vendored pure-JavaScript Ed25519 (RFC 8032), written for
// the Accord Wallet extension. No dependencies, no remote code.
// Uses BigInt field arithmetic with extended twisted-Edwards coordinates
// and WebCrypto (crypto.subtle) only for SHA-256 / SHA-512 digests.
//
// Verified against the RFC 8032 test vectors (see test in README notes):
//   seed 9d61b19d...e7f60 -> pub d75a9801...7511a,
//   empty-message signature e5564300...7a100b.
//
// Address derivation matches Go (accord-mainnet crypto.go):
//   address = "accord1" + hex(SHA-256(publicKey)[0:20])
(function (root) {
  'use strict';

  var P = (1n << 255n) - 19n;                       // field prime 2^255 - 19
  var D = mod(-121665n * modInv(121666n, P));       // Edwards d = -121665/121666
  var L = (1n << 252n) + 27742317777372353535851937790883648493n; // group order
  var I = modPow(2n, (P - 1n) / 4n, P);            // sqrt(-1) mod p

  function mod(a) { var r = a % P; return r < 0n ? r + P : r; }
  function modL(a) { var r = a % L; return r < 0n ? r + L : r; }

  function modPow(base, exp, m) {
    var b = ((base % m) + m) % m, e = exp, r = 1n;
    while (e > 0n) {
      if (e & 1n) r = (r * b) % m;
      b = (b * b) % m;
      e >>= 1n;
    }
    return r;
  }
  function modInv(a, m) { return modPow(a, m - 2n, m); }

  // --- byte helpers (little-endian) ---
  function bytesToBigIntLE(bytes) {
    var n = 0n;
    for (var i = bytes.length - 1; i >= 0; i--) n = (n << 8n) | BigInt(bytes[i]);
    return n;
  }
  function bigIntToBytesLE(n, len) {
    var out = new Uint8Array(len);
    for (var i = 0; i < len; i++) { out[i] = Number(n & 0xffn); n >>= 8n; }
    return out;
  }
  function hexToBytes(hex) {
    hex = hex.replace(/^\s+|\s+$/g, '').toLowerCase();
    if (hex.length % 2 !== 0) throw new Error('odd-length hex');
    var out = new Uint8Array(hex.length / 2);
    for (var i = 0; i < out.length; i++) {
      var v = parseInt(hex.substr(i * 2, 2), 16);
      if (isNaN(v)) throw new Error('invalid hex');
      out[i] = v;
    }
    return out;
  }
  function bytesToHex(bytes) {
    var s = '';
    for (var i = 0; i < bytes.length; i++) {
      s += ('0' + bytes[i].toString(16)).slice(-2);
    }
    return s;
  }
  function concat() {
    var total = 0, i;
    for (i = 0; i < arguments.length; i++) total += arguments[i].length;
    var out = new Uint8Array(total), off = 0;
    for (i = 0; i < arguments.length; i++) { out.set(arguments[i], off); off += arguments[i].length; }
    return out;
  }

  // --- digests (WebCrypto; available in extension pages and Node 19+) ---
  async function sha512(data) {
    var d = await crypto.subtle.digest('SHA-512', data);
    return new Uint8Array(d);
  }
  async function sha256(data) {
    var d = await crypto.subtle.digest('SHA-256', data);
    return new Uint8Array(d);
  }
  async function sha256Hex(data) { return bytesToHex(await sha256(data)); }

  // --- curve: extended coordinates (X, Y, Z, T), a = -1 ---
  function pointAdd(p1, p2) {
    var A = mod(p1.X * p2.X), B = mod(p1.Y * p2.Y), C = mod(p1.T * D * p2.T), Dd = mod(p1.Z * p2.Z);
    var E = mod((p1.X + p1.Y) * (p2.X + p2.Y) - A - B);
    var F = mod(Dd - C), G = mod(Dd + C), H = mod(B + A);
    return { X: mod(E * F), Y: mod(G * H), T: mod(E * H), Z: mod(F * G) };
  }
  function pointDouble(p1) {
    var A = mod(p1.X * p1.X), B = mod(p1.Y * p1.Y), C = mod(2n * p1.Z * p1.Z);
    var Dd = mod(-A), E = mod((p1.X + p1.Y) * (p1.X + p1.Y) - A - B);
    var G = mod(Dd + B), F = mod(G - C), H = mod(Dd - B);
    return { X: mod(E * F), Y: mod(G * H), T: mod(E * H), Z: mod(F * G) };
  }
  function scalarMult(s, point) {
    // Double-and-add from the most significant bit.
    var r = { X: 0n, Y: 1n, Z: 1n, T: 0n }; // identity
    var bits = s.toString(2);
    for (var i = 0; i < bits.length; i++) {
      r = pointDouble(r);
      if (bits[i] === '1') r = pointAdd(r, point);
    }
    return r;
  }
  function toAffine(p) {
    var zInv = modInv(p.Z, P);
    return { x: mod(p.X * zInv), y: mod(p.Y * zInv) };
  }
  function sqrtMod(u, v) {
    // sqrt(u/v) mod p, p = 5 mod 8. Returns null when no square root exists.
    var uv = mod(u * modInv(v, P));
    var x = modPow(uv, (P + 3n) / 8n, P);
    if (mod(x * x) !== uv) {
      x = mod(x * I);
      if (mod(x * x) !== uv) return null;
    }
    return x;
  }
  // Base point: y = 4/5, x even.
  var BASE_Y = mod(4n * modInv(5n, P));
  var BASE_X = (function () {
    var x = sqrtMod(mod(BASE_Y * BASE_Y - 1n), mod(D * BASE_Y * BASE_Y + 1n));
    if (x === null) throw new Error('base point unavailable');
    if (x & 1n) x = P - x; // even x
    return x;
  })();
  var BASE = { X: BASE_X, Y: BASE_Y, Z: 1n, T: mod(BASE_X * BASE_Y) };

  function encodePoint(p) {
    var a = toAffine(p);
    var out = bigIntToBytesLE(a.y, 32);
    if (a.x & 1n) out[31] |= 0x80;
    return out;
  }
  function decodePoint(bytes) {
    if (bytes.length !== 32) throw new Error('bad point length');
    var y = bytesToBigIntLE(new Uint8Array(bytes));
    var sign = (y >> 255n) & 1n;
    y = y & ((1n << 255n) - 1n);
    if (y >= P) throw new Error('point y out of range');
    var x = sqrtMod(mod(y * y - 1n), mod(D * y * y + 1n));
    if (x === null) throw new Error('point not on curve');
    if ((x & 1n) !== sign) x = P - x;
    return { X: x, Y: y, Z: 1n, T: mod(x * y) };
  }

  function clampScalar(h32) {
    var a = bytesToBigIntLE(h32);
    var b = bigIntToBytesLE(a, 32);
    b[0] &= 248; b[31] &= 63; b[31] |= 64;
    return bytesToBigIntLE(b);
  }

  // --- public API ---
  async function keypairFromSeed(seedBytes) {
    if (seedBytes.length !== 32) throw new Error('seed must be 32 bytes');
    var h = await sha512(seedBytes);
    var a = clampScalar(h.slice(0, 32));
    var pub = encodePoint(scalarMult(a, BASE));
    var addr = 'accord1' + bytesToHex((await sha256(pub)).slice(0, 20));
    return {
      seedHex: bytesToHex(seedBytes),
      publicKeyHex: bytesToHex(pub),
      address: addr
    };
  }
  function generateSeed() {
    var s = new Uint8Array(32);
    crypto.getRandomValues(s);
    return s;
  }
  async function generateKeypair() {
    return keypairFromSeed(generateSeed());
  }
  async function addressForPublicKey(publicKeyHex) {
    var pub = hexToBytes(publicKeyHex);
    if (pub.length !== 32) throw new Error('public key must be 32 bytes');
    return 'accord1' + bytesToHex((await sha256(pub)).slice(0, 20));
  }
  async function signMessage(seedHex, messageBytes) {
    var seed = hexToBytes(seedHex);
    if (seed.length !== 32) throw new Error('seed must be 32 bytes (64 hex chars)');
    var h = await sha512(seed);
    var a = clampScalar(h.slice(0, 32));
    var prefix = h.slice(32, 64);
    var pub = encodePoint(scalarMult(a, BASE));
    var rHash = await sha512(concat(prefix, messageBytes));
    var r = modL(bytesToBigIntLE(rHash));
    var R = encodePoint(scalarMult(r, BASE));
    var kHash = await sha512(concat(R, pub, messageBytes));
    var k = modL(bytesToBigIntLE(kHash));
    var S = modL(r + k * a);
    return bytesToHex(concat(R, bigIntToBytesLE(S, 32)));
  }
  async function verifyMessage(publicKeyHex, messageBytes, signatureHex) {
    var pub = hexToBytes(publicKeyHex);
    var sig = hexToBytes(signatureHex);
    if (pub.length !== 32 || sig.length !== 64) return false;
    try {
      var A = decodePoint(pub);
      var R = decodePoint(sig.slice(0, 32));
      var S = bytesToBigIntLE(sig.slice(32, 64));
      if (S >= L) return false;
      var kHash = await sha512(concat(sig.slice(0, 32), pub, messageBytes));
      var k = modL(bytesToBigIntLE(kHash));
      var left = scalarMult(S, BASE);
      var right = pointAdd(R, scalarMult(k, A));
      var l = toAffine(left), r2 = toAffine(right);
      return l.x === r2.x && l.y === r2.y;
    } catch (e) { return false; }
  }

  // --- Go-compatible transaction signing ---
  // Go's encoding/json marshals struct fields in declaration order and
  // escapes <, >, & (and U+2028/U+2029) inside strings. Replicate that.
  function goJsonEscape(str) {
    return str.replace(/&/g, '\\u0026').replace(/</g, '\\u003c').replace(/>/g, '\\u003e')
      .replace(/\u2028/g, '\\u2028').replace(/\u2029/g, '\\u2029');
  }
  function goJsonString(str) {
    // JSON.stringify already handles quotes, backslashes and control chars.
    return goJsonEscape(JSON.stringify(str));
  }
  // Build the exact signing payload Go produces for a Tx (tx.go):
  // field order type, from, to?, amount?, invoice_id?, memo?,
  // recipients?, nonce, fee, public_key, chain_id? — signature and hash omitted.
  // chain_id is required since mainnet v1.2: the node rejects any tx without it.
  function canonicalTxPayload(tx) {
    var parts = [];
    parts.push('"type":' + goJsonString(tx.type));
    parts.push('"from":' + goJsonString(tx.from));
    if (tx.to) parts.push('"to":' + goJsonString(tx.to));
    if (tx.amount) parts.push('"amount":' + String(tx.amount));
    if (tx.invoice_id) parts.push('"invoice_id":' + goJsonString(tx.invoice_id));
    if (tx.memo) parts.push('"memo":' + goJsonString(tx.memo));
    if (tx.recipients && tx.recipients.length) {
      var recs = tx.recipients.map(function (r) {
        return '{"address":' + goJsonString(r.address) + ',"amount":' + String(r.amount) + '}';
      }).join(',');
      parts.push('"recipients":[' + recs + ']');
    }
    parts.push('"nonce":' + String(tx.nonce));
    parts.push('"fee":' + String(tx.fee || 0));
    parts.push('"public_key":' + goJsonString(tx.public_key));
    if (tx.chain_id) parts.push('"chain_id":' + goJsonString(tx.chain_id));
    return '{' + parts.join(',') + '}';
  }
  // Sign a tx (fields as above, without signature/hash) and return the
  // complete tx object Go expects on POST /tx, including hash + signature.
  async function signTx(seedHex, tx) {
    var payload = canonicalTxPayload(tx);
    var payloadBytes = new TextEncoder().encode(payload);
    var hash = await sha256Hex(payloadBytes);
    var signature = await signMessage(seedHex, payloadBytes);
    var out = {
      type: tx.type, from: tx.from,
      nonce: tx.nonce, fee: tx.fee || 0, public_key: tx.public_key,
      signature: signature, hash: hash
    };
    // Preserve Go field order in the posted JSON (harmless either way,
    // but keeps the wire format identical to the Go CLI).
    var ordered = {};
    ordered.type = out.type; ordered.from = out.from;
    if (tx.to) ordered.to = tx.to;
    if (tx.amount) ordered.amount = tx.amount;
    if (tx.invoice_id) ordered.invoice_id = tx.invoice_id;
    if (tx.memo) ordered.memo = tx.memo;
    if (tx.recipients && tx.recipients.length) ordered.recipients = tx.recipients;
    ordered.nonce = out.nonce; ordered.fee = out.fee; ordered.public_key = out.public_key;
    if (tx.chain_id) ordered.chain_id = tx.chain_id;
    ordered.signature = out.signature; ordered.hash = out.hash;
    return ordered;
  }

  root.AccordEd = {
    sha256Hex: sha256Hex,
    hexToBytes: hexToBytes,
    bytesToHex: bytesToHex,
    keypairFromSeed: keypairFromSeed,
    generateKeypair: generateKeypair,
    addressForPublicKey: addressForPublicKey,
    signMessage: signMessage,
    verifyMessage: verifyMessage,
    canonicalTxPayload: canonicalTxPayload,
    signTx: signTx
  };
})(typeof globalThis !== 'undefined' ? globalThis : this);
