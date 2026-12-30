
alias Fe = array<u32,20>;
alias Key = array<u32,8>;
@group(0) @binding(0) var<storage, read> secrets: array<Key>;
@group(0) @binding(1) var<storage, read_write> outputs: array<Key>;
fn norm(x: Fe) -> Fe {
  var v = x;
  v[1] += v[0] >> 13u; v[0] &= 8191u;
v[2] += v[1] >> 13u; v[1] &= 8191u;
v[3] += v[2] >> 13u; v[2] &= 8191u;
v[4] += v[3] >> 13u; v[3] &= 8191u;
v[5] += v[4] >> 13u; v[4] &= 8191u;
v[6] += v[5] >> 13u; v[5] &= 8191u;
v[7] += v[6] >> 13u; v[6] &= 8191u;
v[8] += v[7] >> 13u; v[7] &= 8191u;
v[9] += v[8] >> 13u; v[8] &= 8191u;
v[10] += v[9] >> 13u; v[9] &= 8191u;
v[11] += v[10] >> 13u; v[10] &= 8191u;
v[12] += v[11] >> 13u; v[11] &= 8191u;
v[13] += v[12] >> 13u; v[12] &= 8191u;
v[14] += v[13] >> 13u; v[13] &= 8191u;
v[15] += v[14] >> 13u; v[14] &= 8191u;
v[16] += v[15] >> 13u; v[15] &= 8191u;
v[17] += v[16] >> 13u; v[16] &= 8191u;
v[18] += v[17] >> 13u; v[17] &= 8191u;
v[19] += v[18] >> 13u; v[18] &= 8191u;
  v[0] += 19u * (v[19] >> 8u); v[19] &= 255u;
  v[1] += v[0] >> 13u; v[0] &= 8191u;
v[2] += v[1] >> 13u; v[1] &= 8191u;
v[3] += v[2] >> 13u; v[2] &= 8191u;
v[4] += v[3] >> 13u; v[3] &= 8191u;
v[5] += v[4] >> 13u; v[4] &= 8191u;
v[6] += v[5] >> 13u; v[5] &= 8191u;
v[7] += v[6] >> 13u; v[6] &= 8191u;
v[8] += v[7] >> 13u; v[7] &= 8191u;
v[9] += v[8] >> 13u; v[8] &= 8191u;
v[10] += v[9] >> 13u; v[9] &= 8191u;
v[11] += v[10] >> 13u; v[10] &= 8191u;
v[12] += v[11] >> 13u; v[11] &= 8191u;
v[13] += v[12] >> 13u; v[12] &= 8191u;
v[14] += v[13] >> 13u; v[13] &= 8191u;
v[15] += v[14] >> 13u; v[14] &= 8191u;
v[16] += v[15] >> 13u; v[15] &= 8191u;
v[17] += v[16] >> 13u; v[16] &= 8191u;
v[18] += v[17] >> 13u; v[17] &= 8191u;
v[19] += v[18] >> 13u; v[18] &= 8191u;
  v[0] += 19u * (v[19] >> 8u); v[19] &= 255u;
  return v;
}
fn add(a: Fe, b: Fe) -> Fe {
  return norm(Fe(a[0] + b[0],a[1] + b[1],a[2] + b[2],a[3] + b[3],a[4] + b[4],a[5] + b[5],a[6] + b[6],a[7] + b[7],a[8] + b[8],a[9] + b[9],a[10] + b[10],a[11] + b[11],a[12] + b[12],a[13] + b[13],a[14] + b[14],a[15] + b[15],a[16] + b[16],a[17] + b[17],a[18] + b[18],a[19] + b[19]));
}
fn sub(a: Fe, b: Fe) -> Fe {
  // Add 2p before subtraction, keeping every digit nonnegative.
  return norm(Fe(a[0] + 16346u - b[0],a[1] + 16382u - b[1],a[2] + 16382u - b[2],a[3] + 16382u - b[3],a[4] + 16382u - b[4],a[5] + 16382u - b[5],a[6] + 16382u - b[6],a[7] + 16382u - b[7],a[8] + 16382u - b[8],a[9] + 16382u - b[9],a[10] + 16382u - b[10],a[11] + 16382u - b[11],a[12] + 16382u - b[12],a[13] + 16382u - b[13],a[14] + 16382u - b[14],a[15] + 16382u - b[15],a[16] + 16382u - b[16],a[17] + 16382u - b[17],a[18] + 16382u - b[18],a[19] + 510u - b[19]));
}
fn scale(a: Fe, k: u32) -> Fe {
  return norm(Fe(a[0] * k,a[1] * k,a[2] * k,a[3] * k,a[4] * k,a[5] * k,a[6] * k,a[7] * k,a[8] * k,a[9] * k,a[10] * k,a[11] * k,a[12] * k,a[13] * k,a[14] * k,a[15] * k,a[16] * k,a[17] * k,a[18] * k,a[19] * k));
}
fn mul(a: Fe, b: Fe) -> Fe {
  let q0 = a[0] * vec4u(b[0],b[1],b[2],b[3]) + a[1] * vec4u(0u,b[0],b[1],b[2]) + a[2] * vec4u(0u,0u,b[0],b[1]) + a[3] * vec4u(0u,0u,0u,b[0]);
let q1 = a[0] * vec4u(b[4],b[5],b[6],b[7]) + a[1] * vec4u(b[3],b[4],b[5],b[6]) + a[2] * vec4u(b[2],b[3],b[4],b[5]) + a[3] * vec4u(b[1],b[2],b[3],b[4]) + a[4] * vec4u(b[0],b[1],b[2],b[3]) + a[5] * vec4u(0u,b[0],b[1],b[2]) + a[6] * vec4u(0u,0u,b[0],b[1]) + a[7] * vec4u(0u,0u,0u,b[0]);
let q2 = a[0] * vec4u(b[8],b[9],b[10],b[11]) + a[1] * vec4u(b[7],b[8],b[9],b[10]) + a[2] * vec4u(b[6],b[7],b[8],b[9]) + a[3] * vec4u(b[5],b[6],b[7],b[8]) + a[4] * vec4u(b[4],b[5],b[6],b[7]) + a[5] * vec4u(b[3],b[4],b[5],b[6]) + a[6] * vec4u(b[2],b[3],b[4],b[5]) + a[7] * vec4u(b[1],b[2],b[3],b[4]) + a[8] * vec4u(b[0],b[1],b[2],b[3]) + a[9] * vec4u(0u,b[0],b[1],b[2]) + a[10] * vec4u(0u,0u,b[0],b[1]) + a[11] * vec4u(0u,0u,0u,b[0]);
let q3 = a[0] * vec4u(b[12],b[13],b[14],b[15]) + a[1] * vec4u(b[11],b[12],b[13],b[14]) + a[2] * vec4u(b[10],b[11],b[12],b[13]) + a[3] * vec4u(b[9],b[10],b[11],b[12]) + a[4] * vec4u(b[8],b[9],b[10],b[11]) + a[5] * vec4u(b[7],b[8],b[9],b[10]) + a[6] * vec4u(b[6],b[7],b[8],b[9]) + a[7] * vec4u(b[5],b[6],b[7],b[8]) + a[8] * vec4u(b[4],b[5],b[6],b[7]) + a[9] * vec4u(b[3],b[4],b[5],b[6]) + a[10] * vec4u(b[2],b[3],b[4],b[5]) + a[11] * vec4u(b[1],b[2],b[3],b[4]) + a[12] * vec4u(b[0],b[1],b[2],b[3]) + a[13] * vec4u(0u,b[0],b[1],b[2]) + a[14] * vec4u(0u,0u,b[0],b[1]) + a[15] * vec4u(0u,0u,0u,b[0]);
let q4 = a[0] * vec4u(b[16],b[17],b[18],b[19]) + a[1] * vec4u(b[15],b[16],b[17],b[18]) + a[2] * vec4u(b[14],b[15],b[16],b[17]) + a[3] * vec4u(b[13],b[14],b[15],b[16]) + a[4] * vec4u(b[12],b[13],b[14],b[15]) + a[5] * vec4u(b[11],b[12],b[13],b[14]) + a[6] * vec4u(b[10],b[11],b[12],b[13]) + a[7] * vec4u(b[9],b[10],b[11],b[12]) + a[8] * vec4u(b[8],b[9],b[10],b[11]) + a[9] * vec4u(b[7],b[8],b[9],b[10]) + a[10] * vec4u(b[6],b[7],b[8],b[9]) + a[11] * vec4u(b[5],b[6],b[7],b[8]) + a[12] * vec4u(b[4],b[5],b[6],b[7]) + a[13] * vec4u(b[3],b[4],b[5],b[6]) + a[14] * vec4u(b[2],b[3],b[4],b[5]) + a[15] * vec4u(b[1],b[2],b[3],b[4]) + a[16] * vec4u(b[0],b[1],b[2],b[3]) + a[17] * vec4u(0u,b[0],b[1],b[2]) + a[18] * vec4u(0u,0u,b[0],b[1]) + a[19] * vec4u(0u,0u,0u,b[0]);
let q5 = a[1] * vec4u(b[19],0u,0u,0u) + a[2] * vec4u(b[18],b[19],0u,0u) + a[3] * vec4u(b[17],b[18],b[19],0u) + a[4] * vec4u(b[16],b[17],b[18],b[19]) + a[5] * vec4u(b[15],b[16],b[17],b[18]) + a[6] * vec4u(b[14],b[15],b[16],b[17]) + a[7] * vec4u(b[13],b[14],b[15],b[16]) + a[8] * vec4u(b[12],b[13],b[14],b[15]) + a[9] * vec4u(b[11],b[12],b[13],b[14]) + a[10] * vec4u(b[10],b[11],b[12],b[13]) + a[11] * vec4u(b[9],b[10],b[11],b[12]) + a[12] * vec4u(b[8],b[9],b[10],b[11]) + a[13] * vec4u(b[7],b[8],b[9],b[10]) + a[14] * vec4u(b[6],b[7],b[8],b[9]) + a[15] * vec4u(b[5],b[6],b[7],b[8]) + a[16] * vec4u(b[4],b[5],b[6],b[7]) + a[17] * vec4u(b[3],b[4],b[5],b[6]) + a[18] * vec4u(b[2],b[3],b[4],b[5]) + a[19] * vec4u(b[1],b[2],b[3],b[4]);
let q6 = a[5] * vec4u(b[19],0u,0u,0u) + a[6] * vec4u(b[18],b[19],0u,0u) + a[7] * vec4u(b[17],b[18],b[19],0u) + a[8] * vec4u(b[16],b[17],b[18],b[19]) + a[9] * vec4u(b[15],b[16],b[17],b[18]) + a[10] * vec4u(b[14],b[15],b[16],b[17]) + a[11] * vec4u(b[13],b[14],b[15],b[16]) + a[12] * vec4u(b[12],b[13],b[14],b[15]) + a[13] * vec4u(b[11],b[12],b[13],b[14]) + a[14] * vec4u(b[10],b[11],b[12],b[13]) + a[15] * vec4u(b[9],b[10],b[11],b[12]) + a[16] * vec4u(b[8],b[9],b[10],b[11]) + a[17] * vec4u(b[7],b[8],b[9],b[10]) + a[18] * vec4u(b[6],b[7],b[8],b[9]) + a[19] * vec4u(b[5],b[6],b[7],b[8]);
let q7 = a[9] * vec4u(b[19],0u,0u,0u) + a[10] * vec4u(b[18],b[19],0u,0u) + a[11] * vec4u(b[17],b[18],b[19],0u) + a[12] * vec4u(b[16],b[17],b[18],b[19]) + a[13] * vec4u(b[15],b[16],b[17],b[18]) + a[14] * vec4u(b[14],b[15],b[16],b[17]) + a[15] * vec4u(b[13],b[14],b[15],b[16]) + a[16] * vec4u(b[12],b[13],b[14],b[15]) + a[17] * vec4u(b[11],b[12],b[13],b[14]) + a[18] * vec4u(b[10],b[11],b[12],b[13]) + a[19] * vec4u(b[9],b[10],b[11],b[12]);
let q8 = a[13] * vec4u(b[19],0u,0u,0u) + a[14] * vec4u(b[18],b[19],0u,0u) + a[15] * vec4u(b[17],b[18],b[19],0u) + a[16] * vec4u(b[16],b[17],b[18],b[19]) + a[17] * vec4u(b[15],b[16],b[17],b[18]) + a[18] * vec4u(b[14],b[15],b[16],b[17]) + a[19] * vec4u(b[13],b[14],b[15],b[16]);
let q9 = a[17] * vec4u(b[19],0u,0u,0u) + a[18] * vec4u(b[18],b[19],0u,0u) + a[19] * vec4u(b[17],b[18],b[19],0u);
  return norm(Fe(q0[0] + 608u * ((q5[0] & 8191u)),q0[1] + 608u * ((q5[1] & 8191u) + (q5[0] >> 13u)),q0[2] + 608u * ((q5[2] & 8191u) + (q5[1] >> 13u)),q0[3] + 608u * ((q5[3] & 8191u) + (q5[2] >> 13u)),q1[0] + 608u * ((q6[0] & 8191u) + (q5[3] >> 13u)),q1[1] + 608u * ((q6[1] & 8191u) + (q6[0] >> 13u)),q1[2] + 608u * ((q6[2] & 8191u) + (q6[1] >> 13u)),q1[3] + 608u * ((q6[3] & 8191u) + (q6[2] >> 13u)),q2[0] + 608u * ((q7[0] & 8191u) + (q6[3] >> 13u)),q2[1] + 608u * ((q7[1] & 8191u) + (q7[0] >> 13u)),q2[2] + 608u * ((q7[2] & 8191u) + (q7[1] >> 13u)),q2[3] + 608u * ((q7[3] & 8191u) + (q7[2] >> 13u)),q3[0] + 608u * ((q8[0] & 8191u) + (q7[3] >> 13u)),q3[1] + 608u * ((q8[1] & 8191u) + (q8[0] >> 13u)),q3[2] + 608u * ((q8[2] & 8191u) + (q8[1] >> 13u)),q3[3] + 608u * ((q8[3] & 8191u) + (q8[2] >> 13u)),q4[0] + 608u * ((q9[0] & 8191u) + (q8[3] >> 13u)),q4[1] + 608u * ((q9[1] & 8191u) + (q9[0] >> 13u)),q4[2] + 608u * ((q9[2] & 8191u) + (q9[1] >> 13u)),q4[3] + 608u * ((q9[3] & 8191u) + (q9[2] >> 13u))));
}
fn sq(a: Fe) -> Fe { return mul(a,a); }
fn pick(a: Fe, b: Fe, bit: u32) -> Fe {
  return Fe(select(a[0], b[0], bit != 0u),select(a[1], b[1], bit != 0u),select(a[2], b[2], bit != 0u),select(a[3], b[3], bit != 0u),select(a[4], b[4], bit != 0u),select(a[5], b[5], bit != 0u),select(a[6], b[6], bit != 0u),select(a[7], b[7], bit != 0u),select(a[8], b[8], bit != 0u),select(a[9], b[9], bit != 0u),select(a[10], b[10], bit != 0u),select(a[11], b[11], bit != 0u),select(a[12], b[12], bit != 0u),select(a[13], b[13], bit != 0u),select(a[14], b[14], bit != 0u),select(a[15], b[15], bit != 0u),select(a[16], b[16], bit != 0u),select(a[17], b[17], bit != 0u),select(a[18], b[18], bit != 0u),select(a[19], b[19], bit != 0u));
}
fn encode(x: Fe) -> Key {
  var v = norm(x);
  let u = v;
  v[0] += 19u;
  v[1] += v[0] >> 13u; v[0] &= 8191u;
v[2] += v[1] >> 13u; v[1] &= 8191u;
v[3] += v[2] >> 13u; v[2] &= 8191u;
v[4] += v[3] >> 13u; v[3] &= 8191u;
v[5] += v[4] >> 13u; v[4] &= 8191u;
v[6] += v[5] >> 13u; v[5] &= 8191u;
v[7] += v[6] >> 13u; v[6] &= 8191u;
v[8] += v[7] >> 13u; v[7] &= 8191u;
v[9] += v[8] >> 13u; v[8] &= 8191u;
v[10] += v[9] >> 13u; v[9] &= 8191u;
v[11] += v[10] >> 13u; v[10] &= 8191u;
v[12] += v[11] >> 13u; v[11] &= 8191u;
v[13] += v[12] >> 13u; v[12] &= 8191u;
v[14] += v[13] >> 13u; v[13] &= 8191u;
v[15] += v[14] >> 13u; v[14] &= 8191u;
v[16] += v[15] >> 13u; v[15] &= 8191u;
v[17] += v[16] >> 13u; v[16] &= 8191u;
v[18] += v[17] >> 13u; v[17] &= 8191u;
v[19] += v[18] >> 13u; v[18] &= 8191u;
  let overflow = v[19] >> 8u;
  v[19] &= 255u;
  v = pick(u,v,overflow);
  return Key((v[0] << 0u) | (v[1] << 13u) | (v[2] << 26u),(v[2] >> 6u) | (v[3] << 7u) | (v[4] << 20u),(v[4] >> 12u) | (v[5] << 1u) | (v[6] << 14u) | (v[7] << 27u),(v[7] >> 5u) | (v[8] << 8u) | (v[9] << 21u),(v[9] >> 11u) | (v[10] << 2u) | (v[11] << 15u) | (v[12] << 28u),(v[12] >> 4u) | (v[13] << 9u) | (v[14] << 22u),(v[14] >> 10u) | (v[15] << 3u) | (v[16] << 16u) | (v[17] << 29u),(v[17] >> 3u) | (v[18] << 10u) | (v[19] << 23u));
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
}