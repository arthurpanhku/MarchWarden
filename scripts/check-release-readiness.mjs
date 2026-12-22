// Inspect presence only. Never print or persist credential values.
const required = [
  'WARDEN_MACOS_P12_BASE64', 'WARDEN_MACOS_P12_PASSWORD', 'WARDEN_MACOS_SIGNING_IDENTITY',
  'WARDEN_MACOS_NOTARY_KEY_BASE64', 'WARDEN_MACOS_NOTARY_KEY_ID', 'WARDEN_MACOS_NOTARY_ISSUER_ID',
];
const provider = process.env.WARDEN_WINDOWS_SIGNING_PROVIDER || 'certificate-store';
if (provider === 'esigner') {
  required.push('WARDEN_ESIGNER_USERNAME', 'WARDEN_ESIGNER_PASSWORD', 'WARDEN_ESIGNER_CREDENTIAL_ID', 'WARDEN_ESIGNER_CERTIFICATE_SERIAL', 'WARDEN_ESIGNER_TOTP_SECRET');
} else if (provider === 'certificate-store') {
  required.push('WARDEN_WINDOWS_PFX_BASE64', 'WARDEN_WINDOWS_PFX_PASSWORD');
} else {
  throw new Error('Unknown WARDEN_WINDOWS_SIGNING_PROVIDER; use esigner or certificate-store.');
}
const missing = required.filter(name => !process.env[name]?.trim());
if (missing.length) {
  console.error(`Configure these warden-release environment secrets/variables before requesting a release:\n${missing.join('\n')}`);
  process.exitCode = 1;
} else {
  if (provider === 'esigner' && (!/^[0-9a-f-]{36}$/i.test(process.env.WARDEN_ESIGNER_CREDENTIAL_ID) ||
    !/^[0-9a-f]{32,40}$/i.test(process.env.WARDEN_ESIGNER_CERTIFICATE_SERIAL))) {
    throw new Error('Invalid eSigner credential ID or expected certificate serial.');
  }
  if (!process.env.WARDEN_MACOS_SIGNING_IDENTITY.startsWith('Developer ID Application:')) throw new Error('macOS releases require a Developer ID Application identity.');
  console.log('Release configuration is present. Platform jobs will verify the credentials, signatures and corresponding sources.');
}
