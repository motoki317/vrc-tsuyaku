import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { render } from '@solidjs/web';
import { TranslationLog } from '../src/translation-log.jsx';
import { createRoot, flush } from 'solid-js';
import { createClient } from '../src/client.js';
import { fixture, response, settle, stream } from './fixture.js';

let app, log, dispose;
const now = '2026-10-10T12:01:02Z';
function emit(kind, phraseId, extra = {}) {
  log.event({ flow: 'self', time: now, kind, phraseId, ...extra }, Date.parse(now));
}
function renderLog() {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      disconnect() {}
    },
  );
  return render(() => TranslationLog({ app }), document.body);
}
beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] });
  vi.setSystemTime(new Date(now));
  createRoot(d => {
    dispose = d;
    app = createClient();
    log = app.log;
  });
  app.apply(fixture());
  flush();
});
afterEach(() => {
  dispose();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

test('recognition, translation, merge and delivery keep each message at its first bubble', () => {
  emit('recognized', 1, { text: 'a' });
  flush();
  expect(log.rows[0]).toMatchObject({ original: 'a', message: 1 });
  emit('translated', 1, { text: 'A' });
  emit('sent', 1);
  emit('recognized', 2, { flow: 'world', text: 'intervening' });
  emit('translated', 3, { original: 'b', text: 'B' });
  flush();
  expect(log.rows[0].status).toBe('sent');
  expect(log.rows[2].status).toBe('sending');
  emit('merged', 3, { into: 1, original: 'ab', text: 'AB' });
  emit('sent', 3);
  flush();
  expect(log.rows.map(r => r.phraseId)).toEqual([3, 2]);
  expect(log.rows[0]).toMatchObject({ message: 1, original: 'ab', translation: 'AB', status: 'sent' });
  emit('merged', 4, { into: 1, original: 'abc', text: 'ABC' });
  emit('error', 4, { code: 'template', text: 'invalid' });
  emit('error', 1, { text: 'expired' });
  flush();
  expect(log.rows.map(r => r.phraseId)).toEqual([4, 2]);
  expect(log.rows[0]).toMatchObject({ status: 'failed', code: 'template', error: 'invalid' });
});

test('eviction bounds the log and drops a replayed message older than the first row', () => {
  for (let i = 1; i <= 302; i++) emit('recognized', i);
  emit('merged', 304, { into: 1, original: 'replayed', text: 'translation' });
  flush();
  expect(log.rows).toHaveLength(300);
  expect(log.rows[0].phraseId).toBe(3);
  expect(log.rows.at(-1).phraseId).toBe(302);
});

test.each([
  ['translated', 2, {}, 2],
  ['merged', 4, { into: 1 }, 1],
])('replay inserts a %s message before a later skipped phrase', (kind, phraseId, extra, message) => {
  const time = '2026-10-10T12:01:00Z';
  emit('skipped', 3, { flow: 'world', time });
  emit(kind, phraseId, { time, original: 'source', text: 'translation', ...extra });
  flush();
  expect(log.rows.map(row => row.phraseId)).toEqual([phraseId, 3]);
  expect(log.rows[0]).toMatchObject({ message, original: 'source', translation: 'translation' });
});

test('replay inserts a late translation after a message merged into an earlier bubble', () => {
  const time = '2026-10-10T12:01:00Z';
  emit('translated', 1, { time, original: 'a', text: 'A' });
  emit('recognized', 4, { time, text: 'b' });
  emit('translated', 4, { time, original: 'b', text: 'B' });
  emit('merged', 4, { time, into: 1, original: 'ab', text: 'AB' });
  emit('translated', 3, { time, flow: 'world', original: 'c', text: 'C' });
  flush();
  expect(log.rows.map(row => row.phraseId)).toEqual([4, 3]);
  expect(log.rows[0]).toMatchObject({ message: 1, translation: 'AB' });
});

test('replay reorders a translated row when it merges into a missing first phrase', () => {
  const time = '2026-10-10T12:01:00Z';
  emit('skipped', 3, { flow: 'world', time });
  emit('translated', 4, { time, original: 'b', text: 'B' });
  emit('merged', 4, { time, into: 1, original: 'ab', text: 'AB' });
  flush();
  expect(log.rows.map(row => row.phraseId)).toEqual([4, 3]);
  expect(log.rows[0]).toMatchObject({ message: 1, translation: 'AB' });
});

test('replay keeps an already ordered merge ahead of a later state pill', () => {
  const time = '2026-10-10T12:01:00Z';
  emit('translated', 4, { time, original: 'b', text: 'B' });
  emit('state', undefined, { time, flow: 'world', text: 'stopped' });
  emit('merged', 4, { time, into: 1, original: 'ab', text: 'AB' });
  flush();
  expect(log.rows[0]).toMatchObject({ phraseId: 4, message: 1, translation: 'AB' });
  expect(log.rows[1]).toMatchObject({ flow: 'world', pill: 'off' });
});

test('speech ends on recognition or timeout and an older phrase cannot hide a new start', async () => {
  const speak = text => emit('speech', undefined, { text });
  speak('start');
  speak('end');
  flush();
  expect(log.speech.self).toBe('ending');
  speak('start');
  emit('recognized', 1);
  flush();
  await vi.advanceTimersByTimeAsync(2100);
  flush();
  expect(log.speech.self).toBe('open');
  vi.setSystemTime(new Date(now));
  speak('end');
  emit('recognized', 2);
  flush();
  expect(log.speech.self).toBe('');
  speak('start');
  speak('end');
  await vi.advanceTimersByTimeAsync(2000);
  flush();
  expect(log.speech.self).toBe('');
});

test('skips clear ending speech for their own flow and keep their place in the log', () => {
  for (const flow of ['self', 'world']) {
    emit('speech', undefined, { flow, text: 'start' });
    emit('speech', undefined, { flow, text: 'end' });
  }
  flush();
  expect(log.speech.self).toBe('ending');
  expect(log.speech.world).toBe('ending');
  log.follow(false);
  emit('skipped', 1, { flow: 'world', text: '' });
  flush();
  expect(log.speech.world).toBe('');
  expect(log.speech.self).toBe('ending');
  expect(log.rows[0]).toEqual({ phraseId: 1, flow: 'world', time: now, skipped: true });
  expect(log.empty()).toBe(false);
  emit('speech', undefined, { text: 'start' });
  emit('skipped', 2, { text: '' });
  emit('recognized', 3, { text: 'Next phrase' });
  flush();
  expect(log.speech.self).toBe('open');
  expect(log.rows.map(row => row.phraseId)).toEqual([1, 2, 3]);
  expect(log.unread()).toBe(3);
});

test('skipped bubbles display only a localized icon and no delivery status', () => {
  const unmount = renderLog();
  try {
    emit('skipped', 1, { flow: 'world', text: '' });
    emit('skipped', 2, { text: '' });
    emit('recognized', 3, { text: 'Next phrase' });
    flush();
    const [world, self, next] = document.querySelectorAll('#log-list > li');
    expect(world.classList.contains('world')).toBe(true);
    expect(self.classList.contains('self')).toBe(true);
    expect(log.rows[1]).toEqual({ phraseId: 2, flow: 'self', time: now, skipped: true });
    for (const [row, label] of [
      [world, "Others' voices: Skipped"],
      [self, 'My voice: Skipped'],
    ]) {
      const bubble = row.querySelector('.bubble');
      expect(bubble.textContent).toBe('');
      expect(bubble.querySelector(`[role="img"][aria-label="${label}"] use`).getAttribute('href')).toBe(
        '#i-skip-forward',
      );
    }
    expect(self.querySelector('.delivery')).toBeNull();
    expect(next.querySelector('.bubble').textContent).toBe('Next phrase');
    const state = fixture();
    state.settings.UI.Language = 'ja';
    app.apply(state);
    flush();
    expect(world.querySelector('.bubble [role="img"]').getAttribute('aria-label')).toBe('相手の声：スキップ');
    expect(self.querySelector('.bubble [role="img"]').getAttribute('aria-label')).toBe('自分の声：スキップ');
  } finally {
    unmount();
  }
});

test('only live pills, translations and skips announce, and running resolves errors for its own flow', async () => {
  log.event({ kind: 'state', flow: 'world', text: 'stopped', time: now }, Date.parse(now) + 1);
  log.event({ kind: 'skipped', flow: 'world', phraseId: 8, text: '', time: now }, Date.parse(now) + 1);
  await vi.advanceTimersByTimeAsync(50);
  flush();
  expect(app.announcement()).toBe('');
  emit('error', undefined, { code: 'unexpected', text: 'problem' });
  emit('error', undefined, { flow: 'world', text: 'other' });
  await vi.advanceTimersByTimeAsync(50);
  flush();
  expect(app.announcement()).toBe("My voice: Stopped by an error problem\nOthers' voices: Stopped by an error other");
  emit('state', undefined, { text: 'running' });
  emit('translated', 9, { text: 'Hi' });
  await vi.advanceTimersByTimeAsync(50);
  flush();
  expect(app.announcement()).toBe('My voice: On\nMy voice: Hi');
  expect(log.rows[2].resolved).toBe(true);
  expect(log.rows[3].resolved).toBeUndefined();
  emit('skipped', 10, { flow: 'world', text: '' });
  await vi.advanceTimersByTimeAsync(50);
  flush();
  expect(app.announcement()).toBe("Others' voices: Skipped");
});

test.each(['self', 'world'])('a selection in the original of %s survives the translation', flow => {
  const unmount = renderLog();
  try {
    emit('recognized', 1, { flow, text: 'original', sourceLang: 'en', targetLang: 'ja' });
    flush();
    const original = document.querySelector('#log-list [lang=en]');
    getSelection().selectAllChildren(original);
    emit('translated', 1, { flow, original: 'original', text: '訳文', sourceLang: 'en', targetLang: 'ja' });
    flush();
    expect(document.querySelector('#log-list [lang=ja]').textContent).toBe('訳文');
    expect(original.isConnected).toBe(true);
    expect(getSelection().toString()).toBe('original');
  } finally {
    unmount();
  }
});

test.each(['self', 'world'])('a failed translation shows and announces in the %s flow without a pill', async flow => {
  const unmount = renderLog();
  try {
    emit('recognized', 1, { flow, text: 'original', sourceLang: 'en', targetLang: 'ja' });
    emit('error', 1, { flow, text: 'incomplete translation', code: 'unknown' });
    flush();
    const failed = document.querySelector('#log-list [role=img].failed');
    expect(failed.getAttribute('aria-label')).toBe('Translation failed');
    expect(document.querySelector('#log-list .dots, #log-list .pill')).toBeNull();
    vi.advanceTimersByTime(50);
    flush();
    expect(app.announcement()).toContain('Translation failed');
  } finally {
    unmount();
  }
});

test('stopping one flow closes only its pending phrases', () => {
  emit('recognized', 1);
  emit('recognized', 2, { flow: 'world' });
  emit('state', undefined, { text: 'stopped' });
  flush();
  expect(log.rows[0].unfinished).toBe(true);
  expect(log.rows[1].unfinished).toBeUndefined();
});

test('recognition counts unread phrases until following resumes', () => {
  log.follow(false);
  emit('recognized', 1);
  emit('recognized', 2);
  flush();
  expect(log.unread()).toBe(2);
  log.follow(true);
  flush();
  expect(log.unread()).toBe(0);
});

test('the log follows new bubbles until the player scrolls up, then resumes at the bottom', () => {
  const unmount = renderLog();
  try {
    const viewport = document.getElementById('log');
    let height = 700,
      top = 0;
    Object.defineProperties(viewport, {
      clientHeight: { value: 100 },
      scrollHeight: { get: () => height },
      scrollTop: {
        get: () => top,
        set: y => {
          top = Math.min(y, height - 100);
        },
      },
    });
    app.setScreen('translation');
    flush();
    expect(top).toBe(600);
    height = 800;
    emit('recognized', 1);
    flush();
    expect(top).toBe(700);
    viewport.scrollTop = 400;
    viewport.dispatchEvent(new Event('scroll'));
    height = 900;
    emit('recognized', 2);
    flush();
    expect(top).toBe(400);
    viewport.scrollTop = 800;
    viewport.dispatchEvent(new Event('scroll'));
    height = 1000;
    emit('recognized', 3);
    flush();
    expect(top).toBe(900);
  } finally {
    unmount();
  }
});

test('a stream gap closes pending phrases in both flows and phrase events issue no state GET', async () => {
  const events = stream();
  const get = vi.fn(url => {
    if (url === '/api/events') return events.response;
    if (url === '/') return Promise.reject(new Error('exited'));
    return response(fixture());
  });
  vi.stubGlobal('fetch', get);
  const listening = app.listen(log.event, log.closePending);
  await settle();
  function send(id, kind, flow, phraseId, extra) {
    events.send(JSON.stringify({ id, kind, flow, phraseId, time: now, text: 'x', ...extra }) + '\n');
  }
  send(1, 'recognized', 'world', 7);
  send(2, 'translated', 'self', 8);
  send(3, 'merged', 'self', 9, { into: 6, original: 'merged' });
  send(4, 'sent', 'self', 9);
  send(5, 'error', 'self', 9);
  send(7, 'speech', 'world');
  await settle();
  expect(log.rows.map(r => r.phraseId)).toEqual([9, 7, 8]);
  const [merged, recognized, translated] = log.rows;
  expect(merged.status).toBe('failed');
  expect(recognized.unfinished).toBe(true);
  expect(translated.status).toBe('unfinished');
  expect(get.mock.calls.map(([url]) => url)).toEqual(['/api/events', '/api/state']);
  send(8, 'state', 'world');
  await settle();
  expect(get.mock.calls.filter(([url]) => url === '/api/state')).toHaveLength(2);
  events.send('{"kind":"exit"}\n');
  await listening;
});

test('events within 50 ms share an announcement and a later repeat clears it first', async () => {
  emit('error', undefined, { text: 'problem' });
  await vi.advanceTimersByTimeAsync(25);
  emit('translated', 1, { text: 'Hello' });
  await vi.advanceTimersByTimeAsync(25);
  flush();
  expect(app.announcement()).toBe('My voice: Stopped by an error problem\nMy voice: Hello');
  emit('translated', 2, { text: 'Hello' });
  await vi.advanceTimersByTimeAsync(50);
  flush();
  expect(app.announcement()).toBe('My voice: Hello');
  emit('translated', 3, { text: 'Hello' });
  await vi.advanceTimersByTimeAsync(49);
  flush();
  expect(app.announcement()).toBe('');
  await vi.advanceTimersByTimeAsync(1);
  flush();
  expect(app.announcement()).toBe('My voice: Hello');
});

test('a translation and an identical skip burst announce together', async () => {
  emit('translated', 1, { flow: 'world', text: 'Hello' });
  for (const id of [2, 3, 4]) emit('skipped', id, { flow: 'world', text: '' });
  await vi.advanceTimersByTimeAsync(50);
  flush();
  expect(app.announcement()).toBe("Others' voices: Hello\nOthers' voices: Skipped");
});

test('drafts replace speech dots without logging, announcing or acquiring delivery status', async () => {
  const unmount = renderLog();
  try {
    log.follow(false);
    emit('partial', undefined, { original: '今日', sourceLang: 'ja' });
    flush();
    expect(document.querySelector('#ghosts').hidden).toBe(true);
    expect(document.querySelector('#dots-self .line').textContent).toBe('今日');
    emit('partial', undefined, { original: '今日', sourceLang: 'ja', text: 'Today', targetLang: 'en' });
    emit('partial', undefined, { flow: 'world', original: 'Now', sourceLang: 'en', text: '今', targetLang: 'ja' });
    flush();
    expect(document.querySelector('#dots-self .secondary[lang=en]').textContent).toBe('Today');
    expect(document.querySelector('#dots-world .primary[lang=ja]').textContent).toBe('今');
    emit('partial', undefined, { original: '今日は', sourceLang: 'ja' });
    emit('partial', undefined, { flow: 'world', original: '別' });
    await vi.advanceTimersByTimeAsync(100);
    flush();
    expect(document.querySelector('#dots-self').textContent).toBe('今日は');
    expect(document.querySelector('.speaking .delivery')).toBeNull();
    expect(log.rows).toHaveLength(0);
    expect(log.unread()).toBe(0);
    expect(app.announcement()).toBe('');
    emit('partial', undefined, {});
    flush();
    expect(document.querySelector('#dots-self .line')).toBeNull();
    expect(document.querySelector('#dots-world .line').textContent).toBe('別');
  } finally {
    unmount();
  }
});

test('a dropped stream and a replay gap clear drafts without losing the event cursor', async () => {
  const first = stream(),
    second = stream();
  const streams = [first, second];
  vi.stubGlobal('fetch', url =>
    url === '/api/events' ? streams.shift().response : url === '/' ? Promise.reject() : response(fixture()),
  );
  const listening = app.listen(log.event, log.closePending);
  await settle();
  const draft = '{"kind":"partial","id":0,"flow":"self","original":"今"}\n';
  first.send('{"id":1,"kind":"recognized","flow":"self","phraseId":1}\n' + draft);
  await settle();
  expect(log.drafts.self.original).toBe('今');
  first.fail();
  await settle();
  expect(log.drafts.self).toBeUndefined();
  await vi.advanceTimersByTimeAsync(2000);
  await settle();
  second.send(draft + '{"id":2,"kind":"recognized","flow":"self","phraseId":2}\n');
  await settle();
  expect(log.drafts.self.original).toBe('今');
  second.send('{"id":4,"kind":"recognized","flow":"world","phraseId":3}\n');
  await settle();
  expect(log.drafts.self).toBeUndefined();
  second.send('{"kind":"exit"}\n');
  await listening;
});

test('an unsent translation has no delivery indicator', () => {
  const stop = renderLog();
  emit('translated', 1, { original: 'a', text: 'A' });
  flush();
  expect(log.rows[0].status).toBe('sending');
  emit('unsent', 1);
  log.closePending();
  flush();
  expect(document.querySelector('.delivery').hidden).toBe(true);
  expect(log.rows[0].translation).toBe('A');
  stop();
});
