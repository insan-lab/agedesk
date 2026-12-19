import { describe, expect, it } from 'vitest';
import { answered, applyPrompt, current, dropWaiting, type Prompt } from './prompts';

const p = (id: number, kind: Prompt['kind'], extra: Partial<Prompt> = {}): Prompt => ({ id, kind, plugin: 'yubikey', text: 't', ...extra });

describe('applyPrompt', () => {
  it('does not queue messages', () => expect(applyPrompt([], p(1, 'message'))).toEqual([]));
  it('queues questions in order', () => {
    const q = applyPrompt(applyPrompt([], p(1, 'secret')), p(2, 'confirm'));
    expect(q.map((x) => x.id)).toEqual([1, 2]);
    expect(current(q)?.id).toBe(1);
  });
  it('shows a waiting notice once per plugin, behind questions', () => {
    let q = applyPrompt([], p(3, 'waiting'));
    q = applyPrompt(q, p(4, 'waiting'));
    expect(q).toHaveLength(1);
    q = applyPrompt(q, p(5, 'secret'));
    expect(q.map((x) => x.id)).toEqual([5]); // a question replaces the notice
    q = applyPrompt(q, p(6, 'waiting', { plugin: 'tpm' }));
    expect(current(q)?.id).toBe(5);
  });
  it('closes the prompt an error refers to, and any waiting notice', () => {
    let q = applyPrompt(applyPrompt([], p(1, 'secret')), p(2, 'secret'));
    q = applyPrompt(q, p(9, 'error', { ref: 1 }));
    expect(q.map((x) => x.id)).toEqual([2]);
    expect(applyPrompt([p(3, 'waiting')], p(10, 'error', { ref: 0 }))).toEqual([]);
  });
  it('answered and dropWaiting', () => {
    expect(answered([p(1, 'secret'), p(2, 'confirm')], 1).map((x) => x.id)).toEqual([2]);
    expect(dropWaiting([p(1, 'waiting'), p(2, 'secret')]).map((x) => x.id)).toEqual([2]);
    expect(current([])).toBeNull();
  });
});
