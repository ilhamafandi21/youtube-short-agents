'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const { isPublicSourceUrl, sanitizeResearchSources, evaluateScriptEvidence } = require('./research-source-validator');

test('accepts HTTPS public sources', () => {
  assert.equal(isPublicSourceUrl('https://www.youtube.com/watch?v=abc123'), true);
  assert.equal(isPublicSourceUrl('https://example.org/research'), true);
});

test('rejects unsafe or malformed source URLs', () => {
  for (const url of [
    'http://example.org',
    'javascript:alert(1)',
    'file:///etc/passwd',
    'https://user:pass@example.org/private',
    'https://localhost/admin',
    'https://service.internal/data',
    'https://127.0.0.1/private',
    'https://10.0.0.8/private',
    'https://192.168.1.5/private',
    'not a URL'
  ]) assert.equal(isPublicSourceUrl(url), false, url);
});

test('sanitizes, deduplicates, and caps source catalog entries', () => {
  const result = sanitizeResearchSources([
    { url: 'https://example.org/a', title: 'Valid source', publisher: 'Publisher', publishedAt: '2026-12-01' },
    { url: 'https://example.org/a', title: 'Duplicate', publisher: 'Publisher' },
    { url: 'https://localhost/a', title: 'Private source', publisher: 'Publisher' },
    { url: 'https://example.org/b', title: 'Missing publisher' },
    { url: 'https://example.org/c', title: 'Second source', publisher: 'Publisher', publishedAt: 'invalid' }
  ], 2);
  assert.equal(result.length, 2);
  assert.equal(result[0].title, 'Valid source');
  assert.equal(result[0].publishedAt, '2026-12-01T00:00:00.000Z');
  assert.equal(result[1].publishedAt, null);
});

test('requires human fact-check when claims are missing or unsupported', () => {
  const sources = [{ url: 'https://example.org/fact', title: 'Fact', publisher: 'Publisher' }];
  const verified = evaluateScriptEvidence({ claims: [{ text: 'Claim', sourceUrls: ['https://example.org/fact'] }] }, sources);
  assert.equal(verified.factCheckRequired, false);
  assert.equal(verified.unverifiedClaimCount, 0);

  const unsupported = evaluateScriptEvidence({ claims: [{ text: 'Unsupported', sourceUrls: ['https://evil.example/fake'] }] }, sources);
  assert.equal(unsupported.factCheckRequired, true);
  assert.equal(unsupported.unverifiedClaimCount, 1);

  const noClaims = evaluateScriptEvidence({ claims: [] }, sources);
  assert.equal(noClaims.factCheckRequired, true);
});
