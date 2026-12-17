import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';

import {
  LABEL_CONFLICT,
  LABEL_DUPLICATE,
  STICKY_MARKER,
  jaccardSimilarity,
  normalizeTitle,
  parseMergeTreeOutput,
  runMergeTree,
  triageEvent,
} from './pr-triage.mjs';

function git(cwd, args) {
  return execFileSync('git', args, { cwd, encoding: 'utf8' }).trim();
}

function createTempRepo() {
  const dir = mkdtempSync(join(tmpdir(), 'pr-triage-test-'));
  git(dir, ['init', '-b', 'main']);
  git(dir, ['config', 'user.email', 'test@example.com']);
  git(dir, ['config', 'user.name', 'Test User']);
  writeFileSync(join(dir, 'shared.txt'), 'line 1\nline 2\nline 3\n');
  writeFileSync(join(dir, 'other.txt'), 'hello\n');
  git(dir, ['add', '.']);
  git(dir, ['commit', '-m', 'initial']);
  const baseSha = git(dir, ['rev-parse', 'HEAD']);
  git(dir, ['update-ref', 'refs/remotes/origin/main', baseSha]);
  return { dir, baseSha };
}

function createPRRef(dir, baseSha, prNumber, edits) {
  git(dir, ['checkout', '-B', `tmp-pr-${prNumber}`, baseSha]);
  for (const [file, content] of Object.entries(edits)) {
    writeFileSync(join(dir, file), content);
  }
  git(dir, ['add', '.']);
  git(dir, ['commit', '-m', `pr ${prNumber}`]);
  const headSha = git(dir, ['rev-parse', 'HEAD']);
  git(dir, ['update-ref', `refs/remotes/origin/pr/${prNumber}`, headSha]);
  git(dir, ['checkout', 'main']);
  return headSha;
}

function createFakeGitHub(initialPRs) {
  const prs = new Map(
    initialPRs.map((pr) => [
      pr.number,
      { ...pr, labels: new Set(pr.labels || []) },
    ]),
  );
  const comments = new Map();
  let nextCommentId = 1;

  return {
    prs,
    comments,
    closePR(num) {
      prs.delete(num);
    },
    async listOpenPullRequests(baseBranch) {
      return [...prs.values()]
        .filter((pr) => pr.baseRefName === baseBranch)
        .map((pr) => ({
          number: pr.number,
          title: pr.title,
          baseRefName: pr.baseRefName,
          labels: [...pr.labels],
        }));
    },
    async addLabels(prNumber, labels) {
      const pr = prs.get(prNumber);
      assert.ok(pr, `PR #${prNumber} not found`);
      for (const l of labels) {
        pr.labels.add(l);
      }
    },
    async removeLabel(prNumber, label) {
      const pr = prs.get(prNumber);
      assert.ok(pr, `PR #${prNumber} not found`);
      pr.labels.delete(label);
    },
    async findStickyComment(prNumber) {
      const list = comments.get(prNumber) || [];
      return list.find((c) => c.body.includes(STICKY_MARKER)) || null;
    },
    async createComment(prNumber, body) {
      const list = comments.get(prNumber) || [];
      const comment = { id: nextCommentId++, body };
      list.push(comment);
      comments.set(prNumber, list);
      return comment;
    },
    async updateComment(commentId, body) {
      for (const list of comments.values()) {
        const found = list.find((c) => c.id === commentId);
        if (found) {
          found.body = body;
          return found;
        }
      }
      throw new Error(`Comment ${commentId} not found`);
    },
  };
}

test('normalizeTitle strips conventional prefixes and collapses punctuation', () => {
  assert.equal(normalizeTitle('fix(ci): Restore main CI!'), 'restore main ci');
  assert.equal(normalizeTitle('Restore   main CI'), 'restore main ci');
  assert.equal(normalizeTitle('[WIP] feat: Add tooltip support'), 'add tooltip support');
});

test('jaccardSimilarity computes intersection and score', () => {
  const { score, shared } = jaccardSimilarity(['a.go', 'b.go'], ['b.go', 'c.go']);
  assert.deepEqual(shared, ['b.go']);
  assert.equal(score, 1 / 3);
});

test('parseMergeTreeOutput extracts conflicted files and add/add signal', () => {
  const sample = [
    'deadbeef',
    '100644 1111 2\tfoo/bar.go',
    '100644 2222 3\tfoo/bar.go',
    '',
    'CONFLICT (add/add): Merge conflict in foo/bar.go',
  ].join('\n');
  const parsed = parseMergeTreeOutput(sample);
  assert.equal(parsed.conflicted, true);
  assert.equal(parsed.hasAddAdd, true);
  assert.deepEqual(parsed.files, ['foo/bar.go']);
});

test('git merge-tree detects content conflict, add/add conflict, and cleans up on PR close', async () => {
  const { dir, baseSha } = createTempRepo();
  try {
    createPRRef(dir, baseSha, 10, { 'shared.txt': 'line 1\nfrom PR 10\nline 3\n' });
    createPRRef(dir, baseSha, 11, { 'shared.txt': 'line 1\nfrom PR 11\nline 3\n' });
    createPRRef(dir, baseSha, 12, { 'other.txt': 'hello from PR 12\n' });

    const directConflict = runMergeTree(
      dir,
      'refs/remotes/origin/main',
      'refs/remotes/origin/pr/10',
      'refs/remotes/origin/pr/11',
    );
    assert.equal(directConflict.conflicted, true);
    assert.deepEqual(directConflict.files, ['shared.txt']);

    const github = createFakeGitHub([
      { number: 10, title: 'fix: update shared logic', baseRefName: 'main', labels: [] },
      { number: 11, title: 'Update shared logic', baseRefName: 'main', labels: [] },
      { number: 12, title: 'docs: update other file', baseRefName: 'main', labels: [] },
    ]);

    const fakeFetch = (_repoDir, _base, nums) => new Set(nums);

    await triageEvent({
      eventAction: 'opened',
      targetPRNumber: 11,
      baseBranch: 'main',
      repoDir: dir,
      github,
      threshold: 0.5,
      fetchRefs: fakeFetch,
    });

    assert.equal(github.prs.get(11).labels.has(LABEL_CONFLICT), true);
    assert.equal(github.prs.get(11).labels.has(LABEL_DUPLICATE), true);
    assert.equal(github.prs.get(10).labels.has(LABEL_CONFLICT), true);
    assert.equal(github.prs.get(10).labels.has(LABEL_DUPLICATE), true);
    assert.equal(github.prs.get(12).labels.size, 0);

    assert.equal((github.comments.get(11) || []).length, 1);
    assert.match(github.comments.get(11)[0].body, /#10/);
    assert.match(github.comments.get(11)[0].body, /shared\.txt/);
    assert.equal((github.comments.get(10) || []).length, 1);
    assert.match(github.comments.get(10)[0].body, /#11/);
    assert.equal((github.comments.get(12) || []).length, 0);

    // Re-running synchronize is idempotent and does not duplicate sticky comments.
    const secondRun = await triageEvent({
      eventAction: 'synchronize',
      targetPRNumber: 11,
      baseBranch: 'main',
      repoDir: dir,
      github,
      threshold: 0.5,
      fetchRefs: fakeFetch,
    });
    assert.equal((github.comments.get(11) || []).length, 1);
    assert.equal(secondRun.get(11).commentAction, 'unchanged');

    // Closing PR #11 removes stale conflict/duplicate labels from PR #10 and updates its sticky comment.
    github.closePR(11);
    await triageEvent({
      eventAction: 'closed',
      targetPRNumber: 11,
      baseBranch: 'main',
      repoDir: dir,
      github,
      threshold: 0.5,
      fetchRefs: fakeFetch,
    });

    assert.equal(github.prs.get(10).labels.has(LABEL_CONFLICT), false);
    assert.equal(github.prs.get(10).labels.has(LABEL_DUPLICATE), false);
    assert.equal((github.comments.get(10) || []).length, 1);
    assert.match(github.comments.get(10)[0].body, /No overlapping, duplicate, or conflicting/);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('add/add conflict applies both merge-conflict and duplicate-candidate even with different titles', async () => {
  const { dir, baseSha } = createTempRepo();
  try {
    createPRRef(dir, baseSha, 20, { 'new_feature.go': 'package a\n' });
    createPRRef(dir, baseSha, 21, { 'new_feature.go': 'package b\n', 'extra1.go': '1\n', 'extra2.go': '2\n' });

    const github = createFakeGitHub([
      { number: 20, title: 'Add alpha feature', baseRefName: 'main', labels: [] },
      { number: 21, title: 'Add beta subsystem', baseRefName: 'main', labels: [] },
    ]);

    await triageEvent({
      eventAction: 'opened',
      targetPRNumber: 21,
      baseBranch: 'main',
      repoDir: dir,
      github,
      threshold: 0.9,
      fetchRefs: (_repoDir, _base, nums) => new Set(nums),
    });

    assert.equal(github.prs.get(21).labels.has(LABEL_CONFLICT), true);
    assert.equal(github.prs.get(21).labels.has(LABEL_DUPLICATE), true);
    assert.match(github.comments.get(21)[0].body, /add\/add conflict/);
    assert.match(github.comments.get(21)[0].body, /new_feature\.go/);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});
