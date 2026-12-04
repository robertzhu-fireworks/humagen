import type { ApiClient } from "./generated/client.js";

// Device-only entry point for a trusted client. Keep the wrapped person key on
// the creator's device. Only SealedValue is intended for deployment storage.
export interface VaultOwner {
  tenant: string;
  person: string;
}

// These binary records support structured cloning, including in IndexedDB.
export interface DeviceEnvelope {
  version: 1;
  credentialId: Uint8Array<ArrayBuffer>;
  salt: Uint8Array<ArrayBuffer>;
  iv: Uint8Array<ArrayBuffer>;
  wrappedKey: ArrayBuffer;
}

export interface SealedValue {
  version: 1;
  iv: Uint8Array<ArrayBuffer>;
  ciphertext: ArrayBuffer;
}

export interface VaultRow {
  category: string;
  // Hex encoding of the full 256-bit category and value MAC.
  token: string;
}

const encoder = new TextEncoder();
const aes = { name: "AES-GCM", length: 256 };
const maxValueBytes = 65536;

function ownerContext(owner: VaultOwner): string {
  if (!globalThis.isSecureContext || window.top !== window || !location.hostname ||
      typeof owner.tenant !== "string" || !owner.tenant || owner.tenant.length > 256 ||
      typeof owner.person !== "string" || !/^person:[A-Z2-7]{26,64}$/.test(owner.person)) {
    throw new Error("Invalid device vault context");
  }
  return JSON.stringify(["humagen.device-vault.v1", location.origin, owner.tenant, owner.person]);
}

function rowData(context: string, row: VaultRow) {
  if (typeof row.category !== "string" || !/^[a-z][a-z0-9_-]{0,63}$/.test(row.category) ||
      typeof row.token !== "string" || !/^[0-9a-f]{64}$/.test(row.token)) {
    throw new Error("Invalid vault row");
  }
  return encoder.encode(JSON.stringify([context, "value", row.category, row.token]));
}

function random(size: number) {
  return crypto.getRandomValues(new Uint8Array(size));
}

function gcm(iv: Uint8Array<ArrayBuffer>, additionalData: Uint8Array<ArrayBuffer>) {
  return { name: "AES-GCM", iv, additionalData, tagLength: 128 };
}

function credentialID(bytes: Uint8Array) {
  if (!(bytes instanceof Uint8Array) || bytes.length < 1 || bytes.length > 1023) {
    throw new Error("Invalid device credential");
  }
  return new Uint8Array(bytes);
}

async function passkeyPRF(credentialId: Uint8Array<ArrayBuffer>, salt: Uint8Array<ArrayBuffer>) {
  const credential = await navigator.credentials.get({
    publicKey: {
      challenge: random(32),
      timeout: 60_000,
      rpId: location.hostname,
      allowCredentials: [{ type: "public-key", id: credentialId }],
      userVerification: "required",
      extensions: { prf: { eval: { first: salt } } },
    },
  });
  if (!(credential instanceof PublicKeyCredential) || !(credential.response instanceof AuthenticatorAssertionResponse)) {
    throw new Error("Device passkey required");
  }
  const id = new Uint8Array(credential.rawId);
  const auth = new Uint8Array(credential.response.authenticatorData);
  // User present and verified. Backup-eligible and backed-up credentials would
  // allow this key to follow a synced passkey onto a different device.
  const flags = auth[32];
  const presentAndVerified = (flags & 0x05) === 0x05;
  const permitsBackup = (flags & 0x18) !== 0;
  if (id.length !== credentialId.length || !id.every((b, i) => b === credentialId[i]) ||
      auth.length < 37 || !presentAndVerified || permitsBackup) {
    throw new Error("Verified device-bound passkey required");
  }
  const result = credential.getClientExtensionResults().prf?.results?.first;
  if (!(result instanceof ArrayBuffer) || result.byteLength !== 32) {
    throw new Error("Device passkey does not provide a PRF");
  }
  return result;
}

async function wrappingKey(context: string, credentialId: Uint8Array<ArrayBuffer>, salt: Uint8Array<ArrayBuffer>) {
  const result = await passkeyPRF(credentialId, salt);
  try {
    const secret = await crypto.subtle.importKey("raw", result, "HKDF", false, ["deriveKey"]);
    const info = encoder.encode(JSON.stringify([context, "wrap"]));
    return await crypto.subtle.deriveKey({ name: "HKDF", hash: "SHA-256", salt, info }, secret, aes, false, ["wrapKey", "unwrapKey"]);
  } finally {
    new Uint8Array(result).fill(0);
  }
}

// Supply a credential previously enrolled on this trusted client's origin.
// This local operation makes no identity assertion to the deployment.
export async function createDeviceEnvelope(owner: VaultOwner, enrolledCredentialId: Uint8Array): Promise<DeviceEnvelope> {
  const context = ownerContext(owner);
  const id = credentialID(enrolledCredentialId);
  const personKey = await crypto.subtle.generateKey(aes, true, ["encrypt", "decrypt"]);
  return wrapForDevice(context, id, personKey);
}

async function wrapForDevice(context: string, id: Uint8Array<ArrayBuffer>, personKey: CryptoKey): Promise<DeviceEnvelope> {
  const salt = random(32);
  const iv = random(12);
  const wrapping = await wrappingKey(context, id, salt);
  const wrappedKey = await crypto.subtle.wrapKey("raw", personKey, wrapping, gcm(iv, encoder.encode(context)));
  return { version: 1, credentialId: id, salt, iv, wrappedKey };
}

async function unlock(context: string, envelope: DeviceEnvelope, usage: "encrypt" | "decrypt", forRecovery = false) {
  if (envelope.version !== 1 || envelope.salt.length !== 32 || envelope.iv.length !== 12 || envelope.wrappedKey.byteLength !== 48) {
    throw new Error("Invalid device envelope");
  }
  const id = credentialID(envelope.credentialId);
  const salt = new Uint8Array(envelope.salt);
  const params = gcm(new Uint8Array(envelope.iv), encoder.encode(context));
  const wrapped = envelope.wrappedKey.slice(0);
  const wrapping = await wrappingKey(context, id, salt);
  return crypto.subtle.unwrapKey("raw", wrapped, wrapping, params, aes, forRecovery, [usage]);
}

export async function sealVaultValue(owner: VaultOwner, envelope: DeviceEnvelope, row: VaultRow, value: Uint8Array): Promise<SealedValue> {
  const context = ownerContext(owner);
  const data = rowData(context, row);
  if (value.byteLength < 1 || value.byteLength > maxValueBytes) throw new Error("Invalid vault value size");
  const plaintext = new Uint8Array(value);
  try {
    const key = await unlock(context, envelope, "encrypt");
    const iv = random(12);
    const ciphertext = await crypto.subtle.encrypt(gcm(iv, data), key, plaintext);
    return { version: 1, iv, ciphertext };
  } finally {
    plaintext.fill(0);
  }
}

// Opens one value on the creator's device after a fresh passkey assertion.
// There is no unlocked session, server decryption key or offline tool grant.
export async function openVaultValue(owner: VaultOwner, envelope: DeviceEnvelope, row: VaultRow, value: SealedValue): Promise<ArrayBuffer> {
  const context = ownerContext(owner);
  const data = rowData(context, row);
  if (value.version !== 1 || value.iv.length !== 12 || value.ciphertext.byteLength <= 16 || value.ciphertext.byteLength > maxValueBytes + 16) {
    throw new Error("Invalid sealed value");
  }
  const params = gcm(new Uint8Array(value.iv), data);
  const ciphertext = value.ciphertext.slice(0);
  const key = await unlock(context, envelope, "decrypt");
  return crypto.subtle.decrypt(params, key, ciphertext);
}

// Keep this recovery record with the creator. It contains no plaintext key.
export interface PasskeyPairRecovery {
  version: 1;
  first: Uint8Array<ArrayBuffer>;
  second: Uint8Array<ArrayBuffer>;
  salt: Uint8Array<ArrayBuffer>;
  iv: Uint8Array<ArrayBuffer>;
  wrappedKey: ArrayBuffer;
}

function recoveryCredentials(first: Uint8Array, second: Uint8Array) {
  const ids = { first: credentialID(first), second: credentialID(second) };
  if (ids.first.length === ids.second.length && ids.first.every((b, i) => b === ids.second[i])) {
    throw new Error("Two distinct recovery passkeys required");
  }
  return ids;
}

// Both PRF outputs enter HKDF. The record alone, or either output alone,
// cannot derive the AES key that wraps the person key.
async function pairWrappingKey(context: string, ids: ReturnType<typeof recoveryCredentials>, salt: Uint8Array<ArrayBuffer>) {
  const info = encoder.encode(JSON.stringify([context, "passkey-pair-recovery", Array.from(ids.first), Array.from(ids.second)]));
  const first = await passkeyPRF(ids.first, salt);
  try {
    const material = await crypto.subtle.importKey("raw", first, "HKDF", false, ["deriveKey"]);
    const second = await passkeyPRF(ids.second, salt);
    try {
      return await crypto.subtle.deriveKey({ name: "HKDF", hash: "SHA-256", salt: second, info }, material, aes, false, ["wrapKey", "unwrapKey"]);
    } finally {
      new Uint8Array(second).fill(0);
    }
  } finally {
    new Uint8Array(first).fill(0);
  }
}

export async function createPasskeyPairRecovery(owner: VaultOwner, envelope: DeviceEnvelope, first: Uint8Array, second: Uint8Array): Promise<PasskeyPairRecovery> {
  const context = ownerContext(owner);
  const ids = recoveryCredentials(first, second);
  const salt = random(32);
  const iv = random(12);
  const personKey = await unlock(context, envelope, "decrypt", true);
  const wrapping = await pairWrappingKey(context, ids, salt);
  const wrappedKey = await crypto.subtle.wrapKey("raw", personKey, wrapping, gcm(iv, encoder.encode(context)));
  return { version: 1, ...ids, salt, iv, wrappedKey };
}

export async function restorePasskeyPairRecovery(owner: VaultOwner, record: PasskeyPairRecovery, replacement: Uint8Array): Promise<DeviceEnvelope> {
  const context = ownerContext(owner);
  const id = credentialID(replacement);
  if (record.version !== 1 || record.salt.length !== 32 || record.iv.length !== 12 || record.wrappedKey.byteLength !== 48) {
    throw new Error("Invalid passkey recovery record");
  }
  const ids = recoveryCredentials(record.first, record.second);
  const params = gcm(new Uint8Array(record.iv), encoder.encode(context));
  const wrapped = record.wrappedKey.slice(0);
  const wrapping = await pairWrappingKey(context, ids, new Uint8Array(record.salt));
  const personKey = await crypto.subtle.unwrapKey("raw", wrapped, wrapping, params, aes, true, ["encrypt", "decrypt"]);
  return wrapForDevice(context, id, personKey);
}

// The printed record is an independent bearer secret. Keep it outside the
// deployment. Its authenticated wrapping detects a damaged or misplaced copy.
export async function createPaperRecovery(owner: VaultOwner, envelope: DeviceEnvelope): Promise<string> {
  const context = ownerContext(owner);
  const personKey = await unlock(context, envelope, "decrypt", true);
  const record = new Uint8Array(92); // 32-byte recovery key, 12-byte IV, 48-byte wrapped person key
  try {
    const secret = crypto.getRandomValues(record.subarray(0, 32));
    const iv = crypto.getRandomValues(record.subarray(32, 44));
    const recovery = await crypto.subtle.importKey("raw", secret, aes, false, ["wrapKey"]);
    const params = gcm(iv, recoveryData(context));
    const wrapped = await crypto.subtle.wrapKey("raw", personKey, recovery, params);
    record.set(new Uint8Array(wrapped), 44);
    return "HG1." + btoa(String.fromCharCode(...record));
  } finally {
    record.fill(0);
  }
}

function recoveryData(context: string) {
  return encoder.encode(JSON.stringify([context, "paper-recovery"]));
}

// Recovery creates a fresh local envelope for a replacement passkey. Persist
// it only after successfully opening an existing row from the intended vault.
export async function restorePaperRecovery(owner: VaultOwner, printed: string, enrolledCredentialId: Uint8Array): Promise<DeviceEnvelope> {
  const context = ownerContext(owner);
  const id = credentialID(enrolledCredentialId);
  if (typeof printed !== "string" || printed.length !== 128 || !/^HG1\.[A-Za-z0-9+/]{123}=$/.test(printed)) {
    throw new Error("Invalid printed recovery key");
  }
  const binary = atob(printed.slice(4));
  if (btoa(binary) !== printed.slice(4)) throw new Error("Invalid printed recovery key");
  const record = Uint8Array.from(binary, (char) => char.charCodeAt(0));
  try {
    const recovery = await crypto.subtle.importKey("raw", record.subarray(0, 32), aes, false, ["unwrapKey"]);
    const params = gcm(record.subarray(32, 44), recoveryData(context));
    const personKey = await crypto.subtle.unwrapKey("raw", record.subarray(44), recovery, params, aes, true, ["encrypt", "decrypt"]);
    return await wrapForDevice(context, id, personKey);
  } finally {
    record.fill(0);
  }
}

// Preserve the original seal across retries. Only these five fields go on the wire.
export async function storeSealedValue(client: Pick<ApiClient, "storeVaultRow">, row: VaultRow, value: SealedValue): Promise<void> {
  const encode = (bytes: Uint8Array) => btoa(Array.from(bytes, b => String.fromCharCode(b)).join(""));
  await client.storeVaultRow({
    row: { category: row.category, token: row.token },
    sealed: { version: value.version, iv: encode(value.iv), ciphertext: encode(new Uint8Array(value.ciphertext)) },
  });
}

export async function readDeviceValue(client: Pick<ApiClient, "lookupVaultRow">, owner: VaultOwner, envelope: DeviceEnvelope, row: VaultRow): Promise<ArrayBuffer> {
  const selector = { category: row.category, token: row.token };
  const sealed = await client.lookupVaultRow(selector);
  if (sealed.version !== 1 || typeof sealed.iv !== "string" || sealed.iv.length !== 16 ||
      typeof sealed.ciphertext !== "string" || sealed.ciphertext.length > 87404) {
    throw new Error("Invalid sealed value");
  }
  const decode = (s: string) => Uint8Array.from(atob(s), c => c.charCodeAt(0));
  return openVaultValue(owner, envelope, selector, {
    version: sealed.version, iv: decode(sealed.iv), ciphertext: decode(sealed.ciphertext).buffer,
  });
}
