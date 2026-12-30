'use strict';
// RFC 7748, sections 5 and 6.1. Only X25519(k, 9) for new local key pairs.
// Generate literal indices so drivers need no dynamic indexing of field elements.
function publicKeyShader() {
  const list = (n, fn) => Array.from({length: n}, (_, i) => fn(i));
  const digits = fn => 'Fe(' + list(20, fn).join(',') + ')';
  const lines = (n, fn) => list(n, fn).join('\n');
  // Radix 2^13, top limb 8 bits. After two passes only limb 0 may
  // be loose (<= 8210). Even 20 products fit in u32 (20 * 8210^2).
  const carry = lines(19, i => `v[${i+1}] += v[${i}] >> 13u; v[${i}] &= 8191u;`);
  // Compute the schoolbook product, four adjacent coefficients per vector.
  const chunks = lines(10, j => {
    const terms = [];
    for (let i = 0; i < 20; i++) {
      const start = 4*j - i;
      if (start < -3 || start > 19) continue;
      const row = list(4, k => start+k < 0 || start+k >= 20 ? '0u' : `b[${start+k}]`);
      terms.push(`a[${i}] * vec4u(${row.join(',')})`);
    }
    return `let q${j} = ${terms.join(' + ')};`;
  });
  const q = i => `q${Math.floor(i/4)}[${i%4}]`;
  // 2^260 = 608 mod p. Split high coefficients before folding to
  // keep every intermediate below 2^32. q[39] is zero.
  const reduce = digits(i => `${q(i)} + 608u * ((${q(i+20)} & 8191u)${i ? ' + ('+q(i+19)+' >> 13u)' : ''})`);
  const packed = list(8, i => {
    const pieces = [];
    for (let k = 0; k < 20; k++) {
      const shift = 13*k - 32*i;
      if (shift >= 32 || shift <= -13) continue;
      pieces.push(`(v[${k}] ${shift < 0 ? '>>' : '<<'} ${Math.abs(shift)}u)`);
    }
    return pieces.join(' | ');
  });
  return `
alias Fe = array<u32,20>;
alias Key = array<u32,8>;
@group(0) @binding(0) var<storage, read> secrets: array<Key>;
@group(0) @binding(1) var<storage, read_write> outputs: array<Key>;
fn norm(x: Fe) -> Fe {
  var v = x;
  ${carry}
  v[0] += 19u * (v[19] >> 8u); v[19] &= 255u;
  ${carry}
  v[0] += 19u * (v[19] >> 8u); v[19] &= 255u;
  return v;
}
fn add(a: Fe, b: Fe) -> Fe {
  return norm(${digits(i => `a[${i}] + b[${i}]`)});
}
fn sub(a: Fe, b: Fe) -> Fe {
  // Add 2p before subtraction, keeping every digit nonnegative.
  return norm(${digits(i => `a[${i}] + ${i===0?16346:i===19?510:16382}u - b[${i}]`)});
}
fn scale(a: Fe, k: u32) -> Fe {
  return norm(${digits(i => `a[${i}] * k`)});
}
fn mul(a: Fe, b: Fe) -> Fe {
  ${chunks}
  return norm(${reduce});
}
fn sq(a: Fe) -> Fe { return mul(a,a); }
fn pick(a: Fe, b: Fe, bit: u32) -> Fe {
  return ${digits(i => `select(a[${i}], b[${i}], bit != 0u)`)};
}
fn encode(x: Fe) -> Key {
  var v = norm(x);
  let u = v;
  v[0] += 19u;
  ${carry}
  let overflow = v[19] >> 8u;
  v[19] &= 255u;
  v = pick(u,v,overflow);
  return Key(${packed.join(',')});
}
@compute @workgroup_size(64)
fn generate(@builtin(global_invocation_id) id: vec3u) {
  let slot = id.x;
  if (slot >= arrayLength(&secrets)) { return; }
  var k = secrets[slot];
  k[0] &= 0xfffffff8u;
  k[7] = (k[7] & 0x7fffffffu) | 0x40000000u;
  var x2: Fe; x2[0] = 1u;
  var z2: Fe;
  var x3: Fe; x3[0] = 9u;
  var z3 = x2;
  var swap = 0u;
  for (var t = 254; t >= 0; t--) {
    let bit = (k[u32(t) >> 5u] >> (u32(t) & 31u)) & 1u;
    swap ^= bit;
    let x = pick(x2,x3,swap);
    let z = pick(z2,z3,swap);
    let y = pick(x3,x2,swap);
    let w = pick(z3,z2,swap);
    swap = bit;
    let a = add(x,z);
    let aa = sq(a);
    let b = sub(x,z);
    let bb = sq(b);
    let e = sub(aa,bb);
    let da = mul(sub(y,w),a);
    let cb = mul(add(y,w),b);
    x3 = sq(add(da,cb));
    z3 = scale(sq(sub(da,cb)),9u);
    x2 = mul(aa,bb);
    z2 = mul(e,add(aa,scale(e,121665u)));
  }
  // The final swap is zero for a clamped scalar. Invert with the
  // fixed exponent p - 2 = 2^255 - 21 (bits 4 and 2 are clear).
  var inv = z2;
  for (var t = 253; t >= 0; t--) {
    inv = sq(inv);
    if (t != 4 && t != 2) { inv = mul(inv,z2); }
  }
  outputs[slot] = encode(mul(x2,inv));
}`;
}
