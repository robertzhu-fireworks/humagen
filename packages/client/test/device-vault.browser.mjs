import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { test } from "node:test";
import { chromium } from "playwright-core";

test("device-bound PRF protects personal vault rows", { timeout: 75_000 }, async (t) => {
  const browser = await chromium.launch({
    executablePath: process.env.CHROME_PATH,
    chromiumSandbox: true,
  });
  t.after(() => browser.close());
  const page = await browser.newPage();
  const module = await readFile(new URL("../dist/device-vault.js", import.meta.url));
  const extraRequests = [];
  await page.route("**/*", async (route) => {
    switch (route.request().url()) {
      case "https://vault.example.test/":
        return route.fulfill({ contentType: "text/html", body: "<title>Vault test</title>" });
      case "https://vault.example.test/device-vault.js":
        return route.fulfill({ contentType: "text/javascript", body: module });
      default:
        extraRequests.push(route.request().url());
        return route.abort();
    }
  });
  await page.goto("https://vault.example.test/");
  const session = await page.context().newCDPSession(page);
  await session.send("WebAuthn.enable", { enableUI: false });
  const { authenticatorId } = await session.send("WebAuthn.addVirtualAuthenticator", {
    options: {
      protocol: "ctap2", ctap2Version: "ctap2_1", transport: "internal",
      hasResidentKey: true, hasUserVerification: true, isUserVerified: true, hasPrf: true,
    },
  });
  const results = await page.evaluate(async () => {
    const vault = await import("/device-vault.js");
    async function enroll(name) {
      const credential = await navigator.credentials.create({ publicKey: {
        rp: { name: "Device vault test" },
        user: { id: crypto.getRandomValues(new Uint8Array(32)), name, displayName: name },
        challenge: crypto.getRandomValues(new Uint8Array(32)),
        pubKeyCredParams: [{ type: "public-key", alg: -7 }],
        authenticatorSelection: { userVerification: "required" },
        extensions: { prf: {} },
      }});
      return new Uint8Array(credential.rawId);
    }
    async function rejected(fn) {
      try { await fn(); return false; } catch { return true; }
    }
    const owner = { tenant: "tenant-a", person: "person:" + "A".repeat(26) };
    const row = { category: "email", token: "ab".repeat(32) };
    const bytes = new TextEncoder().encode("synthetic@example.invalid");
    const credentialId = await enroll("Creator");
    const otherCredentialId = await enroll("Another person");
    const envelope = await vault.createDeviceEnvelope(owner, credentialId);
    const sealed = await vault.sealVaultValue(owner, envelope, row, bytes);
    let wire;
    await vault.storeSealedValue({ storeVaultRow: async data => { wire = JSON.parse(JSON.stringify(data)); } },
      { ...row, person: owner.person }, { ...sealed, wrappedKey: envelope.wrappedKey });
    const fromStore = await vault.readDeviceValue({ lookupVaultRow: async () => wire.sealed }, owner, envelope, row);
    const copy = structuredClone(sealed);
    const opened = await vault.openVaultValue(owner, envelope, row, copy);
    const second = await vault.sealVaultValue(owner, envelope, row, bytes);
    const otherKey = await vault.createDeviceEnvelope(owner, otherCredentialId);
    const paper = await vault.createPaperRecovery(owner, envelope);
    const restored = await vault.restorePaperRecovery(owner, paper, otherCredentialId);
    const recovered = await vault.openVaultValue(owner, restored, row, copy);
    const corruptPaper = paper.slice(0, 48) + (paper[48] === "A" ? "B" : "A") + paper.slice(49);
    const wrongEnvelope = { ...envelope, credentialId: otherCredentialId };
    const tampered = structuredClone(copy);
    new Uint8Array(tampered.ciphertext)[0] ^= 1;
    // Keep the copied records on this page for the subsequent authenticator checks.
    window.vaultTest = {
      vault, owner, row, envelope, copy, credentialId, enroll, firstRecovery: otherCredentialId,
      recoverAfterLoss: async () => {
        const replacement = await vault.restorePaperRecovery(owner, paper, otherCredentialId);
        const clear = await vault.openVaultValue(owner, replacement, row, copy);
        return new TextDecoder().decode(clear) === new TextDecoder().decode(bytes);
      },
    };
    return {
      storedFields: Object.keys(wire).sort().join() === "row,sealed" && Object.keys(wire.row).sort().join() === "category,token" &&
        Object.keys(wire.sealed).sort().join() === "ciphertext,iv,version",
      readsStored: new TextDecoder().decode(fromStore) === new TextDecoder().decode(bytes),
      recovers: new TextDecoder().decode(recovered) === new TextDecoder().decode(bytes),
      corruptPaper: await rejected(() => vault.restorePaperRecovery(owner, corruptPaper, otherCredentialId)),
      misplacedPaper: await rejected(() => vault.restorePaperRecovery({ ...owner, tenant: "other" }, paper, otherCredentialId)),
      opens: new TextDecoder().decode(opened) === new TextDecoder().decode(bytes),
      distinctIV: second.iv.some((x, i) => x !== sealed.iv[i]),
      distinctCiphertext: new Uint8Array(second.ciphertext).some((x, i) => x !== new Uint8Array(copy.ciphertext)[i]),
      otherPerson: await rejected(() => vault.openVaultValue({ ...owner, person: "person:" + "B".repeat(26) }, envelope, row, copy)),
      otherTenant: await rejected(() => vault.openVaultValue({ ...owner, tenant: "tenant-b" }, envelope, row, copy)),
      otherPasskey: await rejected(() => vault.openVaultValue(owner, wrongEnvelope, row, copy)),
      otherKey: await rejected(() => vault.openVaultValue(owner, otherKey, row, copy)),
      otherCategory: await rejected(() => vault.openVaultValue(owner, envelope, { ...row, category: "name" }, copy)),
      otherToken: await rejected(() => vault.openVaultValue(owner, envelope, { ...row, token: "cd".repeat(32) }, copy)),
      tamper: await rejected(() => vault.openVaultValue(owner, envelope, row, tampered)),
    };
  });
  for (const [name, passed] of Object.entries(results)) assert.equal(passed, true, name);
  const credentialId = await page.evaluate(() => btoa(String.fromCharCode(...window.vaultTest.credentialId)));
  const openCopy = () => page.evaluate(async () => {
    const { vault, owner, envelope, row, copy } = window.vaultTest;
    return (await vault.openVaultValue(owner, envelope, row, copy)).byteLength;
  });
  const counter = async () => (await session.send("WebAuthn.getCredential", { authenticatorId, credentialId })).credential.signCount;
  const before = await counter();
  assert.ok(await openCopy() > 0);
  assert.equal(await counter(), before + 1, "each reveal requires a fresh assertion");
  await session.send("WebAuthn.setResponseOverrideBits", { authenticatorId, isBadUV: true });
  await assert.rejects(openCopy(), /device-bound passkey/);
  await session.send("WebAuthn.setResponseOverrideBits", { authenticatorId, isBadUP: true });
  await assert.rejects(openCopy(), /device-bound passkey/);
  await session.send("WebAuthn.setResponseOverrideBits", { authenticatorId });
  await session.send("WebAuthn.setCredentialProperties", { authenticatorId, credentialId, backupEligibility: true, backupState: true });
  await assert.rejects(openCopy(), /device-bound passkey/);
  // Enroll the second recovery passkey on a separate virtual authenticator.
  const presence = (id, enabled) => session.send("WebAuthn.setAutomaticPresenceSimulation", { authenticatorId: id, enabled });
  await presence(authenticatorId, false);
  const backup = await session.send("WebAuthn.addVirtualAuthenticator", {
    options: { protocol: "ctap2", ctap2Version: "ctap2_1", transport: "usb",
      hasResidentKey: true, hasUserVerification: true, isUserVerified: true, hasPrf: true },
  });
  await page.evaluate(async () => {
    const v = window.vaultTest;
    v.secondRecovery = await v.enroll("Second recovery passkey");
    v.replacement = await v.enroll("Replacement");
  });
  const backupIDs = (await session.send("WebAuthn.getCredentials", backup)).credentials.map(c => c.credentialId);
  assert.ok(backupIDs.includes(await page.evaluate(() => btoa(String.fromCharCode(...window.vaultTest.secondRecovery)))));
  // Simulate touching only the authenticator holding the requested credential.
  let missingAuthenticator;
  const prompted = [];
  await page.exposeFunction("selectRecoveryAuthenticator", async (credential) => {
    prompted.push(credential);
    const selected = backupIDs.includes(credential) ? backup.authenticatorId : authenticatorId;
    for (const device of [authenticatorId, backup.authenticatorId]) {
      await presence(device, device === selected && device !== missingAuthenticator);
    }
    return selected === missingAuthenticator;
  });
  await page.evaluate(() => {
    const get = navigator.credentials.get.bind(navigator.credentials);
    navigator.credentials.get = async options => {
      const id = options.publicKey.allowCredentials[0].id;
      const missing = await window.selectRecoveryAuthenticator(btoa(String.fromCharCode(...id)));
      return missing ? get({ ...options, signal: AbortSignal.timeout(2000) }) : get(options);
    };
  });
  await session.send("WebAuthn.setCredentialProperties", { authenticatorId, credentialId, backupEligibility: false, backupState: false });
  await page.evaluate(async () => {
    const v = window.vaultTest;
    v.pair = await v.vault.createPasskeyPairRecovery(v.owner, v.envelope, v.firstRecovery, v.secondRecovery);
    v.restorePair = (record = v.pair, owner = v.owner) => v.vault.restorePasskeyPairRecovery(owner, record, v.replacement);
  });
  await assert.rejects(page.evaluate(() => {
    const v = window.vaultTest;
    return v.vault.createPasskeyPairRecovery(v.owner, v.envelope, v.firstRecovery, v.firstRecovery.slice());
  }), /distinct recovery passkeys/);
  await assert.rejects(page.evaluate(() => {
    const v = window.vaultTest;
    return v.restorePair({ ...v.pair, second: v.replacement });
  }));
  await assert.rejects(page.evaluate(() => {
    const v = window.vaultTest;
    return v.restorePair(v.pair, { ...v.owner, tenant: "other-tenant" });
  }));
  await session.send("WebAuthn.removeCredential", { authenticatorId, credentialId });
  assert.equal(await page.evaluate(() => window.vaultTest.recoverAfterLoss()), true);
  const recoveredFromPair = await page.evaluate(async () => {
    const v = window.vaultTest;
    const recovered = await v.restorePair(structuredClone(v.pair));
    return new TextDecoder().decode(await v.vault.openVaultValue(v.owner, recovered, v.row, v.copy));
  });
  assert.equal(recoveredFromPair, "synthetic@example.invalid");

  const pairIDs = await page.evaluate(() => [window.vaultTest.firstRecovery, window.vaultTest.secondRecovery]
    .map(id => btoa(String.fromCharCode(...id))));
  for (const [i, unavailable] of [authenticatorId, backup.authenticatorId].entries()) {
    prompted.length = 0;
    missingAuthenticator = unavailable;
    await assert.rejects(page.evaluate(() => window.vaultTest.restorePair()));
    assert.deepEqual(prompted, pairIDs.slice(0, i + 1), "missing passkey stopped recovery before rewrapping");
  }
  assert.deepEqual(extraRequests, []);
});
