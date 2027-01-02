#!/usr/bin/env node

import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

export const STICKY_MARKER = '<!-- pr-triage-sticky -->';
export const LABEL_DUPLICATE = 'duplicate-candidate';
export const LABEL_CONFLICT = 'merge-conflict';

const DEFAULT_JACCARD_THRESHOLD = 0.5;
const FETCH_CHUNK_SIZE = 50;

const CONVENTIONAL_PREFIX_RE =
  /^(?:(?:\[[^\]]+\]\s*)*)(?:feat|fix|chore|docs|ci|refactor|perf|test|build|style|revert|wip)(?:\([^)]*\))?!?:\s*/i;

export function normalizeTitle(title) {
  if (!title || typeof title !== 'string') {
    return '';
  }
  let cleaned = title.trim().toLowerCase();
  while (CONVENTIONAL_PREFIX_RE.test(cleaned)) {
    cleaned = cleaned.replace(CONVENTIONAL_PREFIX_RE, '').trim();
  }
  return cleaned
    .replace(/[^a-z0-9]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();
}

export function jaccardSimilarity(filesA, filesB) {
  const setA = new Set(filesA);
  const setB = new Set(filesB);
  const shared = [];
  for (const file of setA) {
    if (setB.has(file)) {
      shared.push(file);
    }
  }
  shared.sort();
  const unionSize = setA.size + setB.size - shared.length;
  const score = unionSize === 0 ? 0 : shared.length / unionSize;
  return { score, shared };
}

export function parseMergeTreeOutput(stdout) {
  const text = String(stdout || '');
  const lines = text.split(/\r?\n/);
  const files = new Set();
  let hasAddAdd = false;

  let inFileSection = true;
  for (let i = 1; i < lines.length; i++) {
    const line = lines[i];
    if (inFileSection) {
      if (line === '') {
        inFileSection = false;
        continue;
      }
      const tabIdx = line.indexOf('\t');
      if (tabIdx !== -1) {
        const filePath = line.slice(tabIdx + 1).trim();
        if (filePath) {
          files.add(filePath);
        }
      }
      continue;
    }
    if (/^CONFLICT \(add\/add\):/i.test(line)) {
      hasAddAdd = true;
    }
    const match = line.match(/^CONFLICT \([^)]+\):.*\bin\s+(.+)$/);
    if (match && match[1]) {
      files.add(match[1].trim());
    }
  }

  return {
    conflicted: true,
    files: [...files].sort(),
    hasAddAdd,
  };
}

export function runGit(repoDir, args, { allowFailure = false } = {}) {
  try {
    const stdout = execFileSync('git', args, {
      cwd: repoDir,
      encoding: 'utf8',
      maxBuffer: 16 * 1024 * 1024,
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    return { status: 0, stdout, stderr: '' };
  } catch (err) {
    if (allowFailure && typeof err.status === 'number') {
      return {
        status: err.status,
        stdout: String(err.stdout || ''),
        stderr: String(err.stderr || ''),
      };
    }
    throw err;
  }
}

export function runMergeTree(repoDir, baseRef, headA, headB) {
  const res = runGit(
    repoDir,
    ['merge-tree', '--write-tree', '--merge-base', baseRef, headA, headB],
    { allowFailure: true },
  );
  if (res.status === 0) {
    return { conflicted: false, files: [], hasAddAdd: false };
  }
  if (res.status === 1) {
    return parseMergeTreeOutput(res.stdout);
  }
  throw new Error(`git merge-tree failed (${res.status}): ${res.stderr || res.stdout}`);
}

export function getChangedFiles(repoDir, baseRef, headRef) {
  let res = runGit(repoDir, ['diff', '--name-only', `${baseRef}...${headRef}`], {
    allowFailure: true,
  });
  if (res.status !== 0) {
    res = runGit(repoDir, ['diff', '--name-only', baseRef, headRef], {
      allowFailure: true,
    });
  }
  if (res.status !== 0) {
    return [];
  }
  return [...new Set(res.stdout.split(/\r?\n/).map((l) => l.trim()).filter(Boolean))].sort();
}

export function fetchPRRefs(repoDir, baseBranch, prNumbers) {
  runGit(repoDir, ['fetch', '--no-tags', 'origin', `${baseBranch}:refs/remotes/origin/${baseBranch}`]);
  const fetched = new Set();
  for (let i = 0; i < prNumbers.length; i += FETCH_CHUNK_SIZE) {
    const chunk = prNumbers.slice(i, i + FETCH_CHUNK_SIZE);
    const refspecs = chunk.map((num) => `+refs/pull/${num}/head:refs/remotes/origin/pr/${num}`);
    const res = runGit(repoDir, ['fetch', '--no-tags', 'origin', ...refspecs], { allowFailure: true });
    if (res.status === 0) {
      for (const num of chunk) {
        fetched.add(num);
      }
      continue;
    }
    for (const num of chunk) {
      const single = runGit(
        repoDir,
        ['fetch', '--no-tags', 'origin', `+refs/pull/${num}/head:refs/remotes/origin/pr/${num}`],
        { allowFailure: true },
      );
      if (single.status === 0) {
        fetched.add(num);
      }
    }
  }
  return fetched;
}

export function evaluatePR({
  repoDir,
  baseRef,
  targetPR,
  openPRs,
  filesByPR,
  threshold = DEFAULT_JACCARD_THRESHOLD,
  pairCache = new Map(),
}) {
  const targetFiles = filesByPR.get(targetPR.number) || [];
  const targetNormTitle = normalizeTitle(targetPR.title);
  const relations = [];
  let hasConflict = false;
  let hasDuplicate = false;

  for (const peer of openPRs) {
    if (peer.number === targetPR.number) {
      continue;
    }
    const peerFiles = filesByPR.get(peer.number) || [];
    const peerNormTitle = normalizeTitle(peer.title);
    const sameTitle = targetNormTitle !== '' && targetNormTitle === peerNormTitle;
    const { score: jaccard, shared } = jaccardSimilarity(targetFiles, peerFiles);

    let mergeResult = { conflicted: false, files: [], hasAddAdd: false };
    if (shared.length > 0 && targetPR.headRef && peer.headRef) {
      const a = Math.min(targetPR.number, peer.number);
      const b = Math.max(targetPR.number, peer.number);
      const key = `${a}:${b}`;
      if (pairCache.has(key)) {
        mergeResult = pairCache.get(key);
      } else {
        mergeResult = runMergeTree(repoDir, baseRef, targetPR.headRef, peer.headRef);
        pairCache.set(key, mergeResult);
      }
    }

    const isConflict = mergeResult.conflicted;
    const isDuplicate = sameTitle || jaccard >= threshold || mergeResult.hasAddAdd;

    if (!isConflict && !isDuplicate && shared.length === 0) {
      continue;
    }

    if (isConflict) {
      hasConflict = true;
    }
    if (isDuplicate) {
      hasDuplicate = true;
    }

    const reasons = [];
    if (sameTitle) {
      reasons.push('matching normalized title');
    }
    if (jaccard >= threshold) {
      reasons.push(`${Math.round(jaccard * 100)}% file overlap`);
    }
    if (mergeResult.hasAddAdd) {
      reasons.push('add/add conflict');
    }
    if (isConflict && !mergeResult.hasAddAdd) {
      reasons.push('content conflict');
    }
    if (reasons.length === 0 && shared.length > 0) {
      reasons.push(`${shared.length} shared file(s)`);
    }

    relations.push({
      peerNumber: peer.number,
      peerTitle: peer.title,
      isConflict,
      isDuplicate,
      sameTitle,
      jaccard,
      sharedFiles: shared,
      conflictedFiles: mergeResult.files,
      hasAddAdd: mergeResult.hasAddAdd,
      reasons,
    });
  }

  relations.sort((a, b) => {
    const scoreA = (a.isConflict ? 2 : 0) + (a.isDuplicate ? 1 : 0);
    const scoreB = (b.isConflict ? 2 : 0) + (b.isDuplicate ? 1 : 0);
    if (scoreA !== scoreB) {
      return scoreB - scoreA;
    }
    return a.peerNumber - b.peerNumber;
  });

  return {
    prNumber: targetPR.number,
    hasConflict,
    hasDuplicate,
    relations,
  };
}

export function renderStickyComment(evaluation, { baseBranch = 'main', threshold = DEFAULT_JACCARD_THRESHOLD } = {}) {
  const lines = [STICKY_MARKER, '### PR Overlap & Conflict Triage', ''];

  if (evaluation.relations.length === 0) {
    lines.push(
      `No overlapping, duplicate, or conflicting open pull requests detected against \`${baseBranch}\`.`,
    );
    return lines.join('\n');
  }

  const labels = [];
  if (evaluation.hasConflict) {
    labels.push(`\`${LABEL_CONFLICT}\``);
  }
  if (evaluation.hasDuplicate) {
    labels.push(`\`${LABEL_DUPLICATE}\``);
  }
  if (labels.length > 0) {
    lines.push(`**Applied labels:** ${labels.join(', ')}`);
    lines.push('');
  }

  lines.push('| Pull Request | Status | Signals | Conflicting / Shared Files |');
  lines.push('| --- | --- | --- | --- |');

  for (const rel of evaluation.relations) {
    const statusParts = [];
    if (rel.isConflict) {
      statusParts.push(`\`${LABEL_CONFLICT}\``);
    }
    if (rel.isDuplicate) {
      statusParts.push(`\`${LABEL_DUPLICATE}\``);
    }
    if (statusParts.length === 0) {
      statusParts.push('file-overlap');
    }

    const fileList = rel.conflictedFiles.length > 0 ? rel.conflictedFiles : rel.sharedFiles;
    const shown = fileList.slice(0, 6).map((f) => `\`${f}\``);
    if (fileList.length > 6) {
      shown.push(`+${fileList.length - 6} more`);
    }
    const safeTitle = String(rel.peerTitle || '').replace(/\|/g, '\\|');
    lines.push(
      `| #${rel.peerNumber} ${safeTitle} | ${statusParts.join(', ')} | ${rel.reasons.join('; ')} | ${shown.join(', ') || '—'} |`,
    );
  }

  lines.push('');
  lines.push('**Recommended consolidation action:**');
  if (evaluation.hasDuplicate) {
    lines.push(
      '- Review the duplicate candidates above and keep a single PR per change (maintainers must manually close superseded PRs; this workflow never auto-closes or auto-merges).',
    );
  }
  if (evaluation.hasConflict) {
    lines.push(
      '- Merge the preferred PR first, then rebase or update the remaining PR(s) against the updated base branch.',
    );
  }
  if (!evaluation.hasDuplicate && !evaluation.hasConflict) {
    lines.push(
      `- Coordinate edits on shared files (Jaccard duplicate threshold: ${Math.round(threshold * 100)}%).`,
    );
  }

  return lines.join('\n');
}

export async function syncPRState(github, pr, evaluation, { baseBranch, threshold }) {
  const currentLabels = new Set(pr.labels || []);
  const toAdd = [];
  const toRemove = [];

  if (evaluation.hasConflict && !currentLabels.has(LABEL_CONFLICT)) {
    toAdd.push(LABEL_CONFLICT);
  } else if (!evaluation.hasConflict && currentLabels.has(LABEL_CONFLICT)) {
    toRemove.push(LABEL_CONFLICT);
  }

  if (evaluation.hasDuplicate && !currentLabels.has(LABEL_DUPLICATE)) {
    toAdd.push(LABEL_DUPLICATE);
  } else if (!evaluation.hasDuplicate && currentLabels.has(LABEL_DUPLICATE)) {
    toRemove.push(LABEL_DUPLICATE);
  }

  if (toAdd.length > 0) {
    await github.addLabels(pr.number, toAdd);
  }
  for (const label of toRemove) {
    await github.removeLabel(pr.number, label);
  }

  const existingSticky = await github.findStickyComment(pr.number);
  const needsComment = evaluation.hasConflict || evaluation.hasDuplicate || evaluation.relations.length > 0;

  if (!needsComment && !existingSticky) {
    return { labelsAdded: toAdd, labelsRemoved: toRemove, commentAction: 'none' };
  }

  const body = renderStickyComment(evaluation, { baseBranch, threshold });
  if (existingSticky) {
    if (existingSticky.body.trim() === body.trim()) {
      return { labelsAdded: toAdd, labelsRemoved: toRemove, commentAction: 'unchanged' };
    }
    await github.updateComment(existingSticky.id, body);
    return { labelsAdded: toAdd, labelsRemoved: toRemove, commentAction: 'updated' };
  }

  await github.createComment(pr.number, body);
  return { labelsAdded: toAdd, labelsRemoved: toRemove, commentAction: 'created' };
}

export async function triageEvent({
  eventAction,
  targetPRNumber,
  baseBranch = 'main',
  repoDir,
  github,
  threshold = DEFAULT_JACCARD_THRESHOLD,
  fetchRefs = fetchPRRefs,
}) {
  const allOpenPRs = await github.listOpenPullRequests(baseBranch);
  const openPRs = allOpenPRs.filter((pr) => pr.baseRefName === baseBranch);

  const prNumbers = openPRs.map((pr) => pr.number);
  const fetched = fetchRefs(repoDir, baseBranch, prNumbers);
  const baseRef = `refs/remotes/origin/${baseBranch}`;

  const filesByPR = new Map();
  for (const pr of openPRs) {
    if (fetched.has(pr.number)) {
      pr.headRef = pr.headRef || `refs/remotes/origin/pr/${pr.number}`;
      filesByPR.set(pr.number, getChangedFiles(repoDir, baseRef, pr.headRef));
    } else {
      filesByPR.set(pr.number, []);
    }
  }

  const pairCache = new Map();
  const prByNumber = new Map(openPRs.map((pr) => [pr.number, pr]));
  const toSync = new Set();

  if (eventAction === 'closed') {
    for (const pr of openPRs) {
      const labels = new Set(pr.labels || []);
      if (labels.has(LABEL_CONFLICT) || labels.has(LABEL_DUPLICATE)) {
        toSync.add(pr.number);
      }
    }
  } else {
    const targetPR = prByNumber.get(targetPRNumber);
    if (targetPR) {
      toSync.add(targetPR.number);
      const targetEval = evaluatePR({
        repoDir,
        baseRef,
        targetPR,
        openPRs,
        filesByPR,
        threshold,
        pairCache,
      });
      for (const rel of targetEval.relations) {
        toSync.add(rel.peerNumber);
      }
      for (const pr of openPRs) {
        const labels = new Set(pr.labels || []);
        if (labels.has(LABEL_CONFLICT) || labels.has(LABEL_DUPLICATE)) {
          toSync.add(pr.number);
        }
      }
    }
  }

  const results = new Map();
  for (const num of toSync) {
    const pr = prByNumber.get(num);
    if (!pr) {
      continue;
    }
    const evaluation = evaluatePR({
      repoDir,
      baseRef,
      targetPR: pr,
      openPRs,
      filesByPR,
      threshold,
      pairCache,
    });
    const syncRes = await syncPRState(github, pr, evaluation, { baseBranch, threshold });
    results.set(num, { evaluation, ...syncRes });
  }

  return results;
}

export function createGitHubClient({ token, owner, repo, apiBase = 'https://api.github.com' }) {
  const headers = {
    Accept: 'application/vnd.github+json',
    Authorization: `Bearer ${token}`,
    'X-GitHub-Api-Version': '2022-11-28',
    'User-Agent': 'gpui-go-pr-triage',
  };

  async function request(path, options = {}) {
    const res = await fetch(`${apiBase}${path}`, {
      ...options,
      headers: { ...headers, ...(options.headers || {}) },
    });
    if (!res.ok) {
      const text = await res.text();
      const err = new Error(`GitHub API ${options.method || 'GET'} ${path} failed (${res.status}): ${text}`);
      err.status = res.status;
      throw err;
    }
    if (res.status === 204) {
      return null;
    }
    return res.json();
  }

  return {
    async listOpenPullRequests(baseBranch) {
      const query = `
        query($owner: String!, $repo: String!, $base: String!, $cursor: String) {
          repository(owner: $owner, name: $repo) {
            pullRequests(states: OPEN, baseRefName: $base, first: 100, after: $cursor) {
              nodes {
                number
                title
                baseRefName
                headRefOid
                labels(first: 25) {
                  nodes {
                    name
                  }
                }
              }
              pageInfo {
                hasNextPage
                endCursor
              }
            }
          }
        }
      `;
      const prs = [];
      let cursor = null;
      for (;;) {
        const data = await request('/graphql', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            query,
            variables: { owner, repo, base: baseBranch, cursor },
          }),
        });
        if (data.errors && data.errors.length > 0) {
          throw new Error(`GraphQL error: ${JSON.stringify(data.errors)}`);
        }
        const conn = data.data.repository.pullRequests;
        for (const node of conn.nodes) {
          prs.push({
            number: node.number,
            title: node.title,
            baseRefName: node.baseRefName,
            headRefOid: node.headRefOid,
            labels: (node.labels?.nodes || []).map((l) => l.name),
          });
        }
        if (!conn.pageInfo.hasNextPage) {
          break;
        }
        cursor = conn.pageInfo.endCursor;
      }
      return prs;
    },

    async addLabels(prNumber, labels) {
      await request(`/repos/${owner}/${repo}/issues/${prNumber}/labels`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ labels }),
      });
    },

    async removeLabel(prNumber, label) {
      try {
        await request(`/repos/${owner}/${repo}/issues/${prNumber}/labels/${encodeURIComponent(label)}`, {
          method: 'DELETE',
        });
      } catch (err) {
        if (err.status !== 404) {
          throw err;
        }
      }
    },

    async findStickyComment(prNumber) {
      let page = 1;
      for (;;) {
        const comments = await request(
          `/repos/${owner}/${repo}/issues/${prNumber}/comments?per_page=100&page=${page}`,
        );
        for (const comment of comments) {
          if (typeof comment.body === 'string' && comment.body.includes(STICKY_MARKER)) {
            return { id: comment.id, body: comment.body };
          }
        }
        if (comments.length < 100) {
          return null;
        }
        page += 1;
      }
    },

    async createComment(prNumber, body) {
      return request(`/repos/${owner}/${repo}/issues/${prNumber}/comments`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ body }),
      });
    },

    async updateComment(commentId, body) {
      return request(`/repos/${owner}/${repo}/issues/comments/${commentId}`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ body }),
      });
    },
  };
}

async function main() {
  const token = process.env.GITHUB_TOKEN;
  const repoFull = process.env.GITHUB_REPOSITORY;
  const eventPath = process.env.GITHUB_EVENT_PATH;
  if (!token || !repoFull || !eventPath) {
    throw new Error('GITHUB_TOKEN, GITHUB_REPOSITORY, and GITHUB_EVENT_PATH are required');
  }

  const [owner, repo] = repoFull.split('/');
  const event = JSON.parse(readFileSync(eventPath, 'utf8'));
  const pr = event.pull_request;
  if (!pr) {
    console.log('No pull_request payload in event; skipping.');
    return;
  }

  const thresholdRaw = Number.parseFloat(process.env.PR_TRIAGE_JACCARD_THRESHOLD || '');
  const threshold = Number.isFinite(thresholdRaw) && thresholdRaw > 0 && thresholdRaw <= 1
    ? thresholdRaw
    : DEFAULT_JACCARD_THRESHOLD;

  const github = createGitHubClient({ token, owner, repo });
  const results = await triageEvent({
    eventAction: event.action,
    targetPRNumber: pr.number,
    baseBranch: pr.base?.ref || 'main',
    repoDir: process.cwd(),
    github,
    threshold,
  });

  for (const [num, res] of results.entries()) {
    console.log(
      `PR #${num}: conflict=${res.evaluation.hasConflict} duplicate=${res.evaluation.hasDuplicate} ` +
        `+labels=[${res.labelsAdded.join(',')}] -labels=[${res.labelsRemoved.join(',')}] comment=${res.commentAction}`,
    );
  }
}

if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) {
  main().catch((err) => {
    console.error(err);
    process.exit(1);
  });
}
