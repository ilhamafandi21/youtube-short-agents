'use strict';

const net = require('node:net');

function isPrivateIPv4(host) {
  const parts = host.split('.').map(Number);
  if (parts.length !== 4 || parts.some(value => !Number.isInteger(value) || value < 0 || value > 255)) return true;
  const [a, b] = parts;
  return a === 0 || a === 10 || a === 127 || a >= 224 ||
    (a === 100 && b >= 64 && b <= 127) ||
    (a === 169 && b === 254) ||
    (a === 172 && b >= 16 && b <= 31) ||
    (a === 192 && b === 168) ||
    (a === 192 && b === 0) ||
    (a === 198 && (b === 18 || b === 19));
}

function isPublicSourceUrl(value) {
  if (typeof value !== 'string' || value.length > 2048) return false;
  let parsed;
  try {
    parsed = new URL(value);
  } catch {
    return false;
  }
  if (parsed.protocol !== 'https:' || parsed.username || parsed.password) return false;
  const host = parsed.hostname.toLowerCase().replace(/^\[|\]$/g, '');
  if (!host || host === 'localhost' || host.endsWith('.localhost') ||
      host.endsWith('.local') || host.endsWith('.internal')) return false;
  const ipVersion = net.isIP(host);
  if (ipVersion === 4 && isPrivateIPv4(host)) return false;
  if (ipVersion === 6 && (host === '::' || host === '::1' || host.startsWith('fc') ||
      host.startsWith('fd') || host.startsWith('fe8') || host.startsWith('fe9') ||
      host.startsWith('fea') || host.startsWith('feb'))) return false;
  if (ipVersion === 0 && !host.includes('.')) return false;
  return true;
}

function sanitizeResearchSources(sources, limit = 30) {
  if (!Array.isArray(sources)) return [];
  const unique = new Map();
  for (const source of sources) {
    if (!source || typeof source !== 'object' || !isPublicSourceUrl(source.url)) continue;
    const url = new URL(source.url).toString();
    if (unique.has(url)) continue;
    const title = String(source.title || '').trim().slice(0, 300);
    const publisher = String(source.publisher || '').trim().slice(0, 160);
    if (!title || !publisher) continue;
    const publishedAt = source.publishedAt && !Number.isNaN(Date.parse(source.publishedAt))
      ? new Date(source.publishedAt).toISOString()
      : null;
    unique.set(url, {
      url,
      title,
      publisher,
      publishedAt,
      sourceType: String(source.sourceType || 'web').slice(0, 40)
    });
    if (unique.size >= Math.max(1, Math.min(100, Number(limit) || 30))) break;
  }
  return [...unique.values()];
}

function evaluateScriptEvidence(script, sources) {
  const catalog = Array.isArray(sources) ? sources : [];
  const allowedUrls = new Set(catalog.map(source => source?.url).filter(Boolean));
  const claims = Array.isArray(script?.claims) ? script.claims : [];
  const unverifiedClaimCount = claims.filter(claim => {
    const urls = Array.isArray(claim?.sourceUrls) ? claim.sourceUrls : [];
    return urls.length === 0 || urls.some(url => !allowedUrls.has(url));
  }).length;
  return {
    factCheckRequired: claims.length === 0 || unverifiedClaimCount > 0,
    claimCount: claims.length,
    unverifiedClaimCount,
    evidenceCount: catalog.length
  };
}

module.exports = { isPublicSourceUrl, sanitizeResearchSources, evaluateScriptEvidence };
