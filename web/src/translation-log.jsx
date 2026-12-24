import { createEffect, createMemo, For, onSettled, untrack } from 'solid-js';
import { Icon } from './icon.jsx';
import { flowIcon } from './downloads.js';
import { eventError, flowLabel, langTag } from './i18n.js';
import { pillLabels, skippedLabel } from './log.js';

const delivery = {
  sending: ['clock', 'state.sending'],
  sent: ['message-square-text', 'state.sentToChatbox'],
  failed: ['circle-alert', 'state.notSent'],
  unfinished: ['circle-slash', 'state.unfinished'],
};

// Destructuring the props would rebuild both paragraphs on each change and drop the player's text selection.
function Lines(props) {
  const self = untrack(() => props.self);
  const from = (
    <p class={'line ' + (self ? 'primary' : 'secondary')} lang={langTag(props.source)}>
      {props.original}
    </p>
  );
  const to = (
    <p class={'line ' + (self ? 'secondary' : 'primary')} lang={langTag(props.target)}>
      {props.translation}
    </p>
  );
  return self ? [from, to] : [to, from];
}

function draftLines(flow, draft) {
  if (draft?.text)
    return (
      <Lines
        self={flow === 'self'}
        original={draft.original}
        source={draft.sourceLang}
        translation={draft.text}
        target={draft.targetLang}
      />
    );
  return (
    <>
      {draft && (
        <span class="line" lang={langTag(draft.sourceLang)}>
          {draft.original}
        </span>
      )}
      <span class="dots">
        <i />
        <i />
        <i />
      </span>
    </>
  );
}

function Phrase({ app, row, first, clock }) {
  const self = row.flow === 'self';
  const translation = () => {
    if (row.translation != null) return row.translation;
    if (row.status === 'failed')
      return (
        <span role="img" aria-label={app.t('state.translationFailed')} class="untranslated failed">
          <Icon name="circle-alert" />
        </span>
      );
    if (row.unfinished)
      return (
        <span role="img" aria-label={app.t('state.unfinished')} class="untranslated">
          <Icon name="circle-slash" />
        </span>
      );
    return (
      <span class="dots" role="img" aria-label={app.t('state.translating')}>
        <i />
        <i />
        <i />
      </span>
    );
  };
  const deliveryText = () => {
    if (row.status === 'sent') return app.t('state.sent');
    return row.status === 'failed' ? app.t('state.notSent') : '';
  };
  const error = () => (self && row.code === 'template' ? eventError(app.t, row.code, row.error) : '');
  return (
    <li class={'msg ' + row.flow + (!self && first() ? ' first' : '')}>
      {!self && (
        <span class="avatar" aria-hidden="true">
          <Icon name="users" />
        </span>
      )}
      <div class="bubble">
        {row.skipped ? (
          <span role="img" aria-label={skippedLabel(app, row.flow)}>
            <Icon name="skip-forward" extra="muted" />
          </span>
        ) : (
          <Lines
            self={self}
            original={row.original}
            source={row.source}
            translation={translation()}
            target={row.target}
          />
        )}
      </div>
      <span class="meta">
        <time dateTime={row.time}>{clock(row.time)}</time>
        {self && !row.skipped && (
          <span class="delivery" hidden={!row.status} data-status={row.status}>
            <Icon name={delivery[row.status]?.[0] || 'clock'} />
            <span aria-hidden="true">{deliveryText()}</span>
            <span class="visually-hidden">{row.status && app.t(delivery[row.status][1])}</span>
          </span>
        )}
      </span>
      <p class="send-error" hidden={!error()}>
        {error()}
      </p>
    </li>
  );
}

function Pill({ app, row, clock }) {
  return (
    <li class={'pill ' + row.pill + (row.resolved ? ' resolved' : '')}>
      <span class="pill-body">
        <span role="img" aria-label={flowLabel(app, row.flow)}>
          <Icon name={flowIcon[row.flow]} />
        </span>
        {row.pill === 'error' && <Icon name="circle-alert" />}
        <span>{app.t(pillLabels[row.pill])}</span>
        <time dateTime={row.time}>{clock(row.time)}</time>
      </span>
    </li>
  );
}

export function TranslationLog({ app }) {
  const log = app.log,
    rows = log.rows;
  const format = createMemo(
    () => new Intl.DateTimeFormat(app.language(), { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }),
  );
  const clock = time => format().format(new Date(time));
  const world = i => rows[i]?.flow === 'world' && !!rows[i].phraseId;
  let viewport,
    column,
    unreadButton,
    lastTop = 0;
  function bottom() {
    viewport.scrollTop = viewport.scrollHeight;
    lastTop = viewport.scrollTop;
    if (document.activeElement === unreadButton) viewport.focus();
    log.follow(true);
  }
  function scroll() {
    if (!viewport.clientHeight) return;
    const top = viewport.scrollTop;
    // New content can move the bottom away without a scroll up. Keep following in that case.
    if (viewport.scrollHeight - top - viewport.clientHeight < 40) {
      if (log.unread()) bottom();
      else log.follow(true);
    } else if (top < lastTop) log.follow(false);
    lastTop = viewport.scrollTop;
  }
  createEffect(app.screen, screen => {
    if (screen === 'translation') bottom();
  });
  createEffect(
    () => rows.at(-1),
    row => {
      if (row && log.following && viewport.clientHeight) bottom();
    },
  );
  onSettled(() => {
    const resize = new ResizeObserver(() => {
      if (log.following && viewport.clientHeight) bottom();
    });
    resize.observe(viewport);
    resize.observe(column);
    return () => resize.disconnect();
  });
  const avatar = name => (
    <span class="avatar">
      <Icon name={name} />
    </span>
  );
  return (
    <>
      <div
        id="log"
        class="log"
        role="log"
        aria-live="off"
        tabindex="0"
        aria-label={app.t('label.log')}
        ref={el => (viewport = el)}
        onScroll={scroll}
      >
        <div class="log-column" ref={el => (column = el)}>
          <ol id="log-list" class="log-list">
            <For each={rows}>
              {(row, i) =>
                row.pill ? (
                  <Pill app={app} row={row} clock={clock} />
                ) : (
                  <Phrase app={app} row={row} first={() => !world(i() - 1)} clock={clock} />
                )
              }
            </For>
          </ol>
          <div
            id="ghosts"
            class="ghosts"
            aria-hidden="true"
            hidden={!log.empty() || !!log.drafts.self || !!log.drafts.world}
          >
            <div class="ghost world">
              {avatar('users')}
              <span class="ghost-bubble" />
            </div>
            <div class="ghost self">
              <span class="ghost-bubble" />
              {avatar('mic')}
            </div>
          </div>
          {['world', 'self'].map(flow => (
            <div
              id={'dots-' + flow}
              class={'msg ' + flow + ' speaking' + (flow === 'world' && !world(rows.length - 1) ? ' first' : '')}
              aria-hidden={log.drafts[flow] ? undefined : 'true'}
              hidden={!log.speech[flow] && !log.drafts[flow]}
            >
              {flow === 'world' && avatar('users')}
              <div class="bubble">{draftLines(flow, log.drafts[flow])}</div>
            </div>
          ))}
        </div>
      </div>
      <button
        type="button"
        id="unread"
        class="unread"
        hidden={!log.unread()}
        ref={el => (unreadButton = el)}
        aria-label={app.t('action.latest', { count: log.unread() })}
        onClick={bottom}
      >
        <Icon name="arrow-down" />
        <span id="unread-count">{log.unread()}</span>
      </button>
    </>
  );
}
