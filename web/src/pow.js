// Finds the number for which SHA-256("salt.number") is the wanted hash.
// Not crypto.subtle: that is missing on plain http, and slow for tiny inputs.
const K = new Int32Array(64);
{
  let n = 0;
  for (let c = 2; n < 64; c++) {
    let prime = true;
    for (let d = 2; d * d <= c; d++) if (c % d === 0) prime = false;
    if (prime) K[n++] = (Math.cbrt(c) % 1) * 2 ** 32;
  }
}
const START = new Int32Array([0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19]);
const W = new Int32Array(64);

// One block. Returns the first two words of the hash in out, enough to
// recognise it.
function hash(bytes, length, out) {
  for (let i = 0; i < 16; i++) W[i] = 0;
  for (let i = 0; i < length; i++) W[i >> 2] |= bytes[i] << (24 - (i & 3) * 8);
  W[length >> 2] |= 0x80 << (24 - (length & 3) * 8);
  W[15] = length * 8;
  for (let i = 16; i < 64; i++) {
    const x = W[i - 15];
    const y = W[i - 2];
    W[i] = (W[i - 16] + W[i - 7] +
      (((x >>> 7) | (x << 25)) ^ ((x >>> 18) | (x << 14)) ^ (x >>> 3)) +
      (((y >>> 17) | (y << 15)) ^ ((y >>> 19) | (y << 13)) ^ (y >>> 10))) | 0;
  }
  let a = START[0];
  let b = START[1];
  let c = START[2];
  let d = START[3];
  let e = START[4];
  let f = START[5];
  let g = START[6];
  let h = START[7];
  for (let i = 0; i < 64; i++) {
    const t = (h + (((e >>> 6) | (e << 26)) ^ ((e >>> 11) | (e << 21)) ^ ((e >>> 25) | (e << 7))) +
      ((e & f) ^ (~e & g)) + K[i] + W[i]) | 0;
    const u = ((((a >>> 2) | (a << 30)) ^ ((a >>> 13) | (a << 19)) ^ ((a >>> 22) | (a << 10))) +
      ((a & b) ^ (a & c) ^ (b & c))) | 0;
    h = g;
    g = f;
    f = e;
    e = (d + t) | 0;
    d = c;
    c = b;
    b = a;
    a = (t + u) | 0;
  }
  out[0] = a + START[0];
  out[1] = b + START[1];
}

// Returns the number, or -1 if there is none up to max.
export function solve(salt, wanted, max) {
  const bytes = new Uint8Array(55);
  const start = salt.length + 1;
  if (start + String(max).length > 55) return -1;
  for (let i = 0; i < salt.length; i++) bytes[i] = salt.charCodeAt(i);
  bytes[start - 1] = 46; // a dot
  const want0 = parseInt(wanted.slice(0, 8), 16) | 0;
  const want1 = parseInt(wanted.slice(8, 16), 16) | 0;
  const out = new Int32Array(2);
  bytes[start] = 48; // the number, as text, starting at "0"
  let digits = 1;
  for (let n = 0; n <= max; n++) {
    hash(bytes, start + digits, out);
    if (out[0] === want0 && out[1] === want1) return n;
    let i = start + digits - 1;
    while (i >= start && bytes[i] === 57) bytes[i--] = 48; // 9 becomes 0, carry
    if (i >= start) bytes[i]++;
    else {
      bytes[start] = 49;
      bytes[start + digits++] = 48;
    }
  }
  return -1;
}
