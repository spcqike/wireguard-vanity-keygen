const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const code = fs.readFileSync(path.join(__dirname,'x25519.js'),'utf8');
fs.writeFileSync(path.join(__dirname,'public.wgsl'),vm.runInNewContext(code+'\npublicKeyShader()'));
